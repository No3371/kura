package radar

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/No3371/kura/internal/fx"
	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/store"
)

// The trend tests run 40 days from t0, so the 30-day window opens on day 10.
const trendEnd = 40

func day(n int) time.Time { return t0.AddDate(0, 0, n) }

type opt func(*store.Row)

func cut(onDay int, price int64) opt {
	return func(r *store.Row) {
		r.PriceJPY = price
		r.PriceHistory = append(r.PriceHistory, store.PricePoint{At: day(onDay), PriceJPY: price})
	}
}

func gone(onDay int) opt {
	return func(r *store.Row) { r.Status, r.GoneAt, r.LastSeen = "gone", day(onDay), day(onDay-1) }
}

func from(source string) opt {
	return func(r *store.Row) { r.Source, r.ID = source, source+r.ID }
}

// bags is n listings of one model, first seen on firstDay and still seen on
// the last day unless an option says otherwise.
func bags(id string, n int, rank listing.Rank, price int64, firstDay int, opts ...opt) []store.Row {
	var out []store.Row
	for i := range n {
		r := row(fmt.Sprint(id, i), "M40156", rank, price, firstDay)
		r.LastSeen = day(trendEnd)
		for _, o := range opts {
			o(&r)
		}
		out = append(out, r)
	}
	return out
}

func join(rs ...[]store.Row) (out []store.Row) {
	for _, r := range rs {
		out = append(out, r...)
	}
	return out
}

func trendEngine(onboarded map[store.Pair]time.Time, rows []store.Row) *Engine {
	e := &Engine{FX: &fx.Converter{Fallback: 0.2}, Now: func() time.Time { return day(trendEnd) }}
	e.build(rows, onboarded, nil, "test")
	return e
}

func TestTrend(t *testing.T) {
	A, C := listing.RankA, listing.RankC
	early := map[store.Pair]time.Time{{Source: "t"}: day(1), {Source: "u"}: day(1)}
	cases := []struct {
		name      string
		onboarded map[store.Pair]time.Time
		rows      []store.Row
		state     string
		pct       float64
		listings  int
	}{
		{"unchanged", early, bags("a", 12, A, 100000, 0), "flat", 0, 12},
		{"all repriced up", early, bags("a", 12, A, 100000, 0, cut(20, 110000)), "up", 0.10, 12},
		{"all repriced down", early, bags("a", 12, A, 100000, 0, cut(20, 90000)), "down", -0.10, 12},
		{"better grade arrives", early, join(bags("a", 6, A, 100000, 0), bags("c", 6, C, 50000, 0),
			bags("n", 6, A, 100000, 20)), "flat", 0, 18},
		{"dearer bags arrive", early, join(bags("a", 10, A, 100000, 0), bags("n", 6, A, 125000, 20)), "flat", 0, 16},
		{"spread too wide", early, join(bags("a", 10, A, 100000, 0), bags("n", 6, A, 200000, 20)), "few_listings", 0, 0},
		{"one listing carries it", early, join(bags("a", 5, A, 100000, 0), bags("g", 1, A, 100000, 0, gone(20)),
			bags("b", 5, A, 106000, 0), bags("n", 1, A, 106000, 20)), "flat", 0, 12},
		{"never onboarded", nil, bags("a", 12, A, 100000, 0, cut(20, 110000)), "short_history", 0, 0},
		{"onboarded inside the window", map[store.Pair]time.Time{{Source: "t"}: day(11)},
			bags("a", 12, A, 100000, 0, cut(20, 110000)), "short_history", 0, 0},
		{"shop silent", early, join(
			bags("a", 12, A, 100000, 0, func(r *store.Row) { r.LastSeen = day(trendEnd - 4) }),
			// Another shop and model keep the last observation at trendEnd.
			bags("x", 1, A, 100000, 0, from("u"), func(r *store.Row) { r.ModelCode = "OTHER" })), "short_history", 0, 0},
		{"nine at one end", early, join(bags("a", 9, A, 100000, 0), bags("n", 3, A, 100000, 20)), "few_listings", 0, 0},
		{"sold out", early, join(bags("a", 12, A, 100000, 0, gone(20)),
			bags("x", 1, A, 100000, 0, func(r *store.Row) { r.ModelCode = "OTHER" })), "few_listings", 0, 0},
		{"name only", early, bags("a", 12, A, 100000, 0, cut(20, 110000), func(r *store.Row) { r.ModelCode = "" }), "no_code", 0, 0},
		// Pooled with the first shop, the arrivals would lift the median 30%.
		{"dearer shop grows", early, join(bags("a", 12, A, 100000, 0), bags("u", 6, A, 130000, 0, from("u")),
			bags("v", 12, A, 130000, 20, from("u"))), "flat", 0, 30},
		// Priced as of the start, not at the later price it sold at.
		{"sold after a cut", early, join(bags("g", 10, A, 100000, 0, cut(15, 80000), gone(20)),
			bags("n", 10, A, 100000, 20)), "flat", 0, 20},
		// A price the shop's page stopped showing is stored as 0.
		{"prices missing now", early, join(bags("a", 10, A, 100000, 0), bags("z", 12, A, 100000, 0, cut(20, 0))), "flat", 0, 22},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := trendEngine(c.onboarded, c.rows)
			it, ms, ok := e.Get(c.rows[0].ID)
			if !ok {
				t.Fatal("no item")
			}
			got := ms.Trend
			if got.State != c.state || math.Abs(got.Pct-c.pct) > 1e-9 || got.Listings != c.listings {
				t.Errorf("trend = %+v, want %s %v over %d", got, c.state, c.pct, c.listings)
			}
			if m, _, _ := e.Model(it.Brand, it.GroupKey); m.Trend != got {
				t.Errorf("Model says %+v, Get says %+v", m.Trend, got)
			}
		})
	}
}

func TestMissingPriceIsNotACut(t *testing.T) {
	e := trendEngine(nil, bags("z", 1, listing.RankA, 100000, 0, cut(20, 0)))
	if it, _, _ := e.Get("t:z0"); it.Drop != nil {
		t.Errorf("drop = %+v", it.Drop)
	}
}
