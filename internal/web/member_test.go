package web

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func (w *watchShop) personas() map[string]persona {
	w.t.Helper()
	rec := w.do(http.MethodGet, "/api/member", "")
	var body struct {
		Personas []persona `json:"personas"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		w.t.Fatalf("GET /api/member: %d %v %s", rec.Code, err, rec.Body)
	}
	out := map[string]persona{}
	for _, p := range body.Personas {
		if p.Name == "" || p.Initial == "" || p.Blurb == "" || p.Watchlist == nil {
			w.t.Errorf("persona = %+v", p)
		}
		out[p.ID] = p
	}
	if len(body.Personas) != 3 || len(out) != 3 {
		w.t.Fatalf("personas = %+v, want three with their own ids", body.Personas)
	}
	return out
}

func watchKeys(p persona) []string {
	out := []string{}
	for _, en := range p.Watchlist {
		out = append(out, en.Key)
	}
	return out
}

func TestMemberAPI(t *testing.T) {
	const day = 24 * hour
	w := newWatchShop(t, 30*day)
	w.onboard("LOUIS VUITTON", "HERMES", "CELINE")
	// NT$20,000 at 0.2: inside every budget. m1's cut is recent, m2's older
	// than the backdated tracked-at.
	for _, id := range []string{"a1", "a2", "a3"} {
		w.seen("LOUIS VUITTON", id, "m1", 100000, 0)
	}
	w.seen("LOUIS VUITTON", "cut", "m2", 120000, 0)
	w.seen("LOUIS VUITTON", "cut", "m2", 100000, 10*day)
	w.seen("LOUIS VUITTON", "sells", "m2", 100000, 2*day)
	// Hermès at NT$400,000: only 林小姐's.
	w.seen("HERMES", "h1", "k1", 2000000, 0)
	// CELINE at NT$160,000: 陳太太's, over 王小姐's budget.
	w.seen("CELINE", "c1", "l1", 800000, 0)
	w.seen("CELINE", "c1", "l1", 750000, 25*day)

	ps := w.personas()
	m1, m2 := modelKey("LOUIS VUITTON", "M1"), modelKey("LOUIS VUITTON", "M2")
	h1, c1 := modelKey("HERMES", "K1"), modelKey("CELINE", "L1")
	for id, want := range map[string][]string{
		"lin":  {m1, h1, "ww:cut"},
		"wang": {m1, m2, "ww:cut"},
		"chen": {c1, "ww:c1"},
	} {
		if got := watchKeys(ps[id]); !reflect.DeepEqual(got, want) {
			t.Errorf("%s tracks %v, want %v", id, got, want)
		}
	}
	// The old cut is still after her tracked-at, and the feed is what the
	// crawl recorded.
	if got, want := eventList(w.watch(ps["lin"].Watchlist...).Events), []string{"drop ww:cut ww:cut"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lin's events = %v, want %v", got, want)
	}

	w.gone("cut", 28*day)
	w.gone("sells", 29*day)
	ps = w.personas()
	if got, want := watchKeys(ps["lin"]), []string{m1, h1, "ww:sells", "ww:cut"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the sales lin tracks %v, want %v", got, want)
	}
	if got, want := eventList(w.watch(ps["lin"].Watchlist...).Events), []string{"gone ww:sells ww:sells", "gone ww:cut ww:cut"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the sales: events = %v, want %v", got, want)
	}

	// No date before the record began, and no pick over budget.
	for id, p := range ps {
		v := w.watch(p.Watchlist...)
		for i, en := range v.Entries {
			if !en.Found || p.Watchlist[i].At.Before(w.t0) {
				t.Errorf("%s: %+v", id, en)
			}
			if limit := map[string]int64{"wang": 50000, "chen": 200000}[id]; limit > 0 && en.Item != nil && en.Item.PriceTWD > limit {
				t.Errorf("%s tracks %s at NT$%d", id, en.Key, en.Item.PriceTWD)
			}
		}
	}
}

// Nothing in budget, and nothing at all: a short or empty list, never an
// invented entry.
func TestMemberAPILittleData(t *testing.T) {
	w := newWatchShop(t, 2*hour)
	if s := w.do(http.MethodGet, "/api/member", "").Body.String(); strings.Count(s, `"watchlist":[]`) != 3 {
		t.Errorf("empty store: %s", s)
	}
	w.seen("CHANEL", "x", "a1", 5000000, 0)
	ps := w.personas()
	if len(ps["wang"].Watchlist) != 0 || len(ps["chen"].Watchlist) != 0 {
		t.Errorf("wang %v, chen %v: want nothing", ps["wang"].Watchlist, ps["chen"].Watchlist)
	}
	if got := ps["lin"].Watchlist; len(got) != 1 || !got[0].At.Equal(w.t0) {
		t.Errorf("lin = %+v, want one model tracked from the first crawl", got)
	}
	if evs := w.watch(ps["lin"].Watchlist...).Events; len(evs) != 0 {
		t.Errorf("events = %+v, want none", evs)
	}
}
