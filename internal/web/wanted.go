package web

import (
	"fmt"
	"hash/fnv"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/No3371/kura/internal/radar"
)

// 大家都在找 ranks models by how many people looked for them this week. Kura
// has no users, so that count is seeded: each model's number is a function of
// its brand, group and the Taipei calendar week, scaled by how much of the
// model Kura has seen listed (in sale plus sold), so popular models usually
// lead and the shelf reshuffles each week instead of freezing. The same
// function answers the model page's 「這週 N 人在找」, so a model reads the same
// number on both. Every other figure on a tile is real: the model's median
// price, its listings in sale, its 30-day asking-price trend and its days to a
// new owner once crawl history allows. Rejected: the canvas's five sample
// models and counts — fixed names could miss the live catalogue, and their
// 行情 would contradict the model pages they link to.

const wantedShelf = 5 // the canvas draws one row of five

var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

// seekers is a model's seeded 「這週 N 人在找」 for the week holding now.
// Base grows with the square root of listings seen, so a model with forty
// listings outranks one with four without drowning it; the weekly factor
// spans 0.55–1.45, enough to reorder neighbours.
func seekers(brand, group string, seen int, now time.Time) int {
	y, w := now.In(taipei).ISOWeek()
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s|%d-W%02d", brand, group, y, w)
	f := 0.55 + 0.9*float64(h.Sum64()%1000)/1000
	n := int(math.Round((6 + 4*math.Sqrt(float64(seen))) * f))
	return max(n, 3)
}

func (s *Server) now() time.Time {
	if s.Radar.Now != nil {
		return s.Radar.Now()
	}
	return time.Now()
}

func (s *Server) modelSeekers(m radar.ModelStats) int {
	return seekers(m.Brand, m.GroupKey, m.Active+m.Sold, s.now())
}

type wantedModel struct {
	Rank int `json:"rank"`
	modelTile
	Seekers int `json:"seekers"`
	// TrendPct is the model's 30-day asking-price change, set only when the
	// radar calls it a rise or a fall.
	TrendPct *float64 `json:"trend_pct,omitempty"`
}

// wanted is the shelf: models with at least one listing in sale, most
// seekers first, so every tile links to something a visitor can buy.
func (s *Server) wanted(r *http.Request) (any, int, error) {
	type cand struct {
		m radar.ModelStats
		n int
	}
	var cs []cand
	for _, m := range s.Radar.Models("", 0) {
		if m.Active > 0 {
			cs = append(cs, cand{m, s.modelSeekers(m)})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].n != cs[j].n {
			return cs[i].n > cs[j].n
		}
		return cs[i].m.Brand+cs[i].m.GroupKey < cs[j].m.Brand+cs[j].m.GroupKey
	})
	out := []wantedModel{}
	for i, c := range cs {
		if i == wantedShelf {
			break
		}
		w := wantedModel{Rank: i + 1, modelTile: s.modelTile(c.m), Seekers: c.n}
		if t := c.m.Trend; t.State == "up" || t.State == "down" {
			w.TrendPct = &t.Pct
		}
		out = append(out, w)
	}
	return out, 0, nil
}
