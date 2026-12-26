package web

import (
	"net/http"
	"slices"
	"time"

	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
)

// The personas are demonstrations: Kura has no accounts, so 登入 offers these
// three made-up members. What each tracks is picked here from live listings to
// suit her taste and budget, and her tracked-at times are backdated, so that a
// visitor arrives to a list with some history behind it. Everything that
// happened since comes from POST /api/watch, for a persona exactly as for a
// real visitor: what the crawl recorded. Rejected: canned notifications — a
// price cut or sale invented for a real listing would contradict that
// listing's own page. With little data a list is shorter, or empty.

const (
	personaModels   = 2 // the design's 追蹤清單（4）: two models and two listings
	personaListings = 2
	personaTracked  = 14 * 24 * time.Hour // how far back tracked-at is set
)

type persona struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Initial   string       `json:"initial"`
	Blurb     string       `json:"blurb"`
	Watchlist []watchEntry `json:"watchlist"`

	brands []string
	maxTWD int64 // 0 = no limit
}

func personas() []persona {
	var all []string
	for _, b := range listing.Brands {
		all = append(all, b.Name)
	}
	return []persona{
		{ID: "lin", Name: "林小姐", Initial: "林", Blurb: "喜歡 LV、愛馬仕和香奈兒的經典款，在意價格合不合理。",
			brands: []string{"LOUIS VUITTON", "HERMES", "CHANEL"}},
		{ID: "wang", Name: "王小姐", Initial: "王", Blurb: "想找第一只精品包，預算 5 萬以內。",
			brands: all, maxTWD: 50000},
		{ID: "chen", Name: "陳太太", Initial: "陳", Blurb: "偏好 CELINE、LOEWE 和 GOYARD，預算 20 萬以內。",
			brands: []string{"CELINE", "LOEWE", "GOYARD"}, maxTWD: 200000},
	}
}

func (p *persona) fits(it *radar.Item) bool {
	return slices.Contains(p.brands, it.Brand) && (p.maxTWD == 0 || it.PriceTWD <= p.maxTWD)
}

func (s *Server) member(*http.Request) (any, int, error) {
	base := s.now().Add(-personaTracked).Truncate(time.Second)
	ps := personas()
	for i := range ps {
		p := &ps[i]
		p.Watchlist = append([]watchEntry{}, s.personaModels(p, base)...)
		p.Watchlist = append(p.Watchlist, s.personaListings(p, base)...)
	}
	return map[string]any{"personas": ps}, 0, nil
}

// personaModels picks models with something on sale the persona could buy:
// one per brand before any brand's second, preferring models that have had a
// notable change she could act on.
func (s *Server) personaModels(p *persona, at time.Time) []watchEntry {
	// Nothing was on record before crawling began.
	if since := s.Radar.Overview().Since; at.Before(since) {
		at = since
	}
	type pick struct {
		key   string
		moved bool // has an event since at, on a listing that fits
	}
	movedFirst := func(ps []pick) {
		slices.SortStableFunc(ps, func(a, b pick) int {
			switch {
			case a.moved == b.moved:
				return 0
			case a.moved:
				return -1
			}
			return 1
		})
	}
	var firsts, rest []pick
	for _, b := range p.brands {
		var picks []pick
		for _, m := range s.Radar.Models(b, 10) {
			_, items, _ := s.Radar.Model(b, m.GroupKey)
			if !slices.ContainsFunc(items, func(it radar.Item) bool { return it.Status == "active" && p.fits(&it) }) {
				continue
			}
			ms, _ := s.Radar.ModelSince(b, m.GroupKey, at)
			picks = append(picks, pick{modelKey(b, m.GroupKey),
				slices.ContainsFunc(ms.Events, func(ev radar.WatchEvent) bool { return p.fits(&ev.Item) })})
		}
		movedFirst(picks)
		if len(picks) > 0 {
			firsts, rest = append(firsts, picks[0]), append(rest, picks[1:]...)
		}
	}
	movedFirst(firsts)
	movedFirst(rest)
	var out []watchEntry
	for _, pk := range append(firsts, rest...) {
		if len(out) == personaModels {
			break
		}
		out = append(out, watchEntry{Key: pk.key, At: at})
	}
	return out
}

// personaListings picks one price cut and one sale the crawl recorded, latest
// first, then more of either, then the brands' best deals. base moves to a day
// before a cut or sale that is older than it, or the persona would have begun
// tracking a listing after the very change she is there to show.
func (s *Server) personaListings(p *persona, base time.Time) []watchEntry {
	type pick struct {
		it radar.Item
		at time.Time // of the cut or sale; zero for a deal
	}
	var cuts, sales, picks []pick
	for _, it := range s.Radar.Drops("", 0) {
		if p.fits(&it) {
			cuts = append(cuts, pick{it, it.Drop.At})
		}
	}
	for _, it := range s.Radar.Gone(0) {
		if p.fits(&it) {
			sales = append(sales, pick{it, *it.GoneAt})
		}
	}
	for i := range personaListings {
		if i < len(cuts) {
			picks = append(picks, cuts[i])
		}
		if i < len(sales) {
			picks = append(picks, sales[i])
		}
	}
	for _, b := range p.brands {
		top, _ := s.Radar.Search(radar.Filter{Brand: b, MaxPriceTWD: p.maxTWD, OnlyDeals: true, Limit: personaListings})
		for _, it := range top {
			picks = append(picks, pick{it: it})
		}
	}
	var out []watchEntry
	for _, pk := range picks {
		if len(out) == personaListings {
			break
		}
		if slices.ContainsFunc(out, func(en watchEntry) bool { return en.Key == pk.it.ID }) {
			continue
		}
		at := base
		if !pk.at.IsZero() && !pk.at.After(at) {
			at = pk.at.Add(-24 * time.Hour)
		}
		if at.Before(pk.it.FirstSeen) {
			at = pk.it.FirstSeen
		}
		out = append(out, watchEntry{Key: pk.it.ID, At: at})
	}
	return out
}
