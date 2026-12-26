package radar

import (
	"math"
	"strings"
	"time"

	"github.com/No3371/kura/internal/store"
)

const (
	// TrendWindow is how far back a model's asking-price trend compares.
	TrendWindow = 30 * 24 * time.Hour
	// TrendMinListings is the fewest comparable listings each end of the
	// window needs before a trend is stated.
	TrendMinListings = 10
	// TrendMinPct is the smallest change called a rise or a fall.
	TrendMinPct = 0.05
	// trendStale: a shop and brand not observed for this long before the end
	// of the window says nothing about prices now.
	trendStale = 3 * 24 * time.Hour
)

// Trend is how a model's asking prices moved over TrendWindow.
type Trend struct {
	// State is up | down | flat, or why nothing is stated: short_history |
	// few_listings | no_code.
	State string `json:"state"`
	// Pct is the signed change, set only for up and down: a flat model's
	// figure is noise, and leaving it out keeps any client from printing it.
	Pct float64 `json:"pct,omitempty"`
	// Listings counts the distinct listings compared, for up, down and flat.
	Listings int `json:"listings,omitempty"`
}

// stratum is one shop's listings at one of its grades, at both ends of the
// window. The slices hold listings, not prices, so one can be left out.
type stratum struct{ start, end []trendPoint }

type trendPoint struct {
	it    *Item
	price float64
}

// trendable reports whether a source and target's listings can enter a trend
// over the window: its first complete sweep finished by start (before that,
// "on sale at start" is only the part of the catalogue Kura had read), and it
// was last observed close enough to end (a shop that stopped answering would
// read as unchanged prices).
func trendable(p store.Pair, onboarded, observed map[store.Pair]time.Time, start, end time.Time) bool {
	at, ok := onboarded[p]
	return ok && !at.After(start) && !observed[p].Before(end.Add(-trendStale))
}

// trendOf compares a model's asking prices at start with those now, within
// each shop and shop grade, and combines the medians' changes weighted by how
// many listings support both ends.
// Rejected: the median of everything in sale then and now — a few more bags in
// a better grade, or from a dearer shop, move it with no price changing.
// Rejected: the same listings then and now — those that sold drop out and
// sellers mostly cut, so it reads as falling for structural reasons.
// Rejected: pooling grades through the rank factors — those are estimates, and
// a mix shift would carry their error into the result.
// Known limit: a listing that left and came back counts as on sale throughout,
// since its gone date is cleared when it reappears.
func trendOf(key string, g []*Item, start time.Time) Trend {
	// One name spans leathers and sizes that move the price more than time does.
	if strings.HasPrefix(key, "name:") {
		return Trend{State: "no_code"}
	}
	type stratumKey struct{ source, code string }
	idx := map[stratumKey]int{}
	var strata []stratum
	eligible := false
	for _, it := range g {
		if !it.trendable {
			continue
		}
		eligible = true
		if it.Condition.Code == "" {
			continue
		}
		k := stratumKey{it.Source, it.Condition.Code}
		i, ok := idx[k]
		if !ok {
			i = len(strata)
			idx[k] = i
			strata = append(strata, stratum{})
		}
		if p, ok := priceAt(it, start); ok && (it.GoneAt == nil || it.GoneAt.After(start)) {
			strata[i].start = append(strata[i].start, trendPoint{it, p})
		}
		if it.Status == "active" && it.PriceJPY > 0 {
			strata[i].end = append(strata[i].end, trendPoint{it, float64(it.PriceJPY)})
		}
	}
	if !eligible {
		return Trend{State: "short_history"}
	}
	compared := map[*Item]bool{}
	var atStart, atEnd int
	for _, s := range strata {
		if _, _, ok := s.change(nil); !ok {
			continue
		}
		atStart += len(s.start)
		atEnd += len(s.end)
		for _, ps := range [][]trendPoint{s.start, s.end} {
			for _, p := range ps {
				compared[p.it] = true
			}
		}
	}
	if atStart < TrendMinListings || atEnd < TrendMinListings {
		return Trend{State: "few_listings"}
	}
	flat := Trend{State: "flat", Listings: len(compared)}
	pct, _ := combined(strata, nil)
	if math.Abs(pct) < TrendMinPct {
		return flat
	}
	// A trend one listing can undo is that listing's, not the model's.
	for it := range compared {
		p, ok := combined(strata, it)
		if !ok || math.Abs(p) < TrendMinPct || (p > 0) != (pct > 0) {
			return flat
		}
	}
	t := Trend{State: "up", Pct: pct, Listings: len(compared)}
	if pct < 0 {
		t.State = "down"
	}
	return t
}

// combined is the weighted change over every stratum that still qualifies
// without the listing `without` (nil = keep all); ok is false when none does.
func combined(strata []stratum, without *Item) (pct float64, ok bool) {
	var sum, weight float64
	for _, s := range strata {
		if d, w, ok := s.change(without); ok {
			sum += w * d
			weight += w
		}
	}
	if weight == 0 {
		return 0, false
	}
	return math.Exp(sum/weight) - 1, true
}

// change is the log change of the stratum's median and its weight. ok is false
// when an end has too few listings or prices too spread for a median to stand
// for them, by the same limits a fair value has.
func (s stratum) change(without *Item) (d, w float64, ok bool) {
	a, b := prices(s.start, without), prices(s.end, without)
	if len(a) < MinComps || len(b) < MinComps || dispersion(a) > mixedDispersion || dispersion(b) > mixedDispersion {
		return 0, 0, false
	}
	na, nb := float64(len(a)), float64(len(b))
	return math.Log(median(b) / median(a)), na * nb / (na + nb), true
}

func prices(ps []trendPoint, without *Item) []float64 {
	out := make([]float64, 0, len(ps))
	for _, p := range ps {
		if p.it != without {
			out = append(out, p.price)
		}
	}
	return out
}

// priceAt is the listing's asking price at t: the last recorded change at or
// before it. ok is false when Kura had not seen the listing by then.
func priceAt(it *Item, t time.Time) (price float64, ok bool) {
	if it.FirstSeen.After(t) {
		return 0, false
	}
	for _, p := range it.History {
		if p.At.After(t) {
			break
		}
		price, ok = float64(p.PriceJPY), true
	}
	return price, ok && price > 0
}
