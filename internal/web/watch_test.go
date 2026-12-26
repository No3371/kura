package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/No3371/kura/internal/fx"
	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
	"github.com/No3371/kura/internal/store"
)

// watchShop is a store plus server for the watchlist tests: source "ww", its
// first sweep of each onboarded brand finished 30 minutes after t0.
type watchShop struct {
	t  *testing.T
	st *store.Store
	h  http.Handler
	t0 time.Time
}

func newWatchShop(t *testing.T, age time.Duration) *watchShop {
	t.Helper()
	listing.RegisterScheme(listing.Scheme{Source: "ww", Name: "テスト", Shop: "テスト店", Graded: "店家鑑定",
		Grades: []listing.Grade{{Code: "A", Label: "ランクA", Short: "A", Rank: listing.RankA}}})
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fxc := &fx.Converter{Fallback: 0.2}
	h := (&Server{Store: st, Radar: &radar.Engine{Store: st, FX: fxc}, FX: fxc,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()
	return &watchShop{t: t, st: st, h: h, t0: time.Now().Add(-age).Truncate(time.Second)}
}

func (w *watchShop) seen(brand, id, code string, price int64, after time.Duration) {
	w.t.Helper()
	l := listing.Listing{Source: "ww", SourceID: id, URL: "u", ImageURL: "https://shop.example/" + id + ".jpg", Brand: brand,
		Title: "t" + id, ModelName: "モデル" + code, ModelCode: code, Grade: "A", Rank: listing.RankA, PriceJPY: price}
	if _, err := w.st.RecordSeen(context.Background(), brand, l, w.t0.Add(after)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *watchShop) onboard(brands ...string) {
	w.t.Helper()
	for _, b := range brands {
		id, err := w.st.StartRun(context.Background(), "ww", b, w.t0)
		if err != nil {
			w.t.Fatal(err)
		}
		if err := w.st.FinishRun(context.Background(), store.Run{ID: id, FinishedAt: w.t0.Add(30 * time.Minute), Complete: true}); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *watchShop) gone(id string, after time.Duration) {
	w.t.Helper()
	if ok, err := w.st.MarkGone(context.Background(), "ww:"+id, w.t0.Add(after)); err != nil || !ok {
		w.t.Fatalf("MarkGone(%s) = %v, %v", id, ok, err)
	}
}

func (w *watchShop) do(method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func (w *watchShop) watch(entries ...watchEntry) watchView {
	w.t.Helper()
	b, _ := json.Marshal(map[string]any{"entries": entries})
	rec := w.do(http.MethodPost, "/api/watch", string(b))
	if rec.Code != http.StatusOK {
		w.t.Fatalf("POST /api/watch: %d %s", rec.Code, rec.Body)
	}
	var v watchView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		w.t.Fatal(err)
	}
	return v
}

func eventList(evs []watchEvent) []string {
	out := []string{}
	for _, ev := range evs {
		out = append(out, ev.Type+" "+ev.Key+" "+ev.Item.ID)
	}
	return out
}

const hour = time.Hour

func TestWatchAPI(t *testing.T) {
	w := newWatchShop(t, 60*hour)
	const lv = "LOUIS VUITTON"
	w.onboard(lv)
	for i, p := range []int64{118000, 120000, 122000} {
		w.seen(lv, "c"+string(rune('1'+i)), "m1", p, 0)
	}
	w.seen(lv, "cut", "m1", 120000, 0)
	w.seen(lv, "cut", "m1", 90000, 20*hour)
	w.seen(lv, "new", "m1", 95000, 25*hour)
	w.seen(lv, "sl", "m/2", 50000, 0)
	at := func(h time.Duration) time.Time { return w.t0.Add(h * hour) }
	model := modelKey(lv, "M1")

	before, err := w.st.Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	v := w.watch(watchEntry{model, at(1)}, watchEntry{modelKey(lv, "M/2"), at(1)})
	if got, want := eventList(v.Events), []string{"new " + model + " ww:new", "below " + model + " ww:cut"}; !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	if m := v.Entries[0].Model; m == nil || m.Active != 5 || m.MinTWD != 18000 || m.ActiveThen != 4 || m.NewSince != 1 ||
		!strings.HasPrefix(m.ImageURL, "https://shop.example/") {
		t.Errorf("model = %+v", m)
	}
	if e := v.Entries[1]; !e.Found || e.Model == nil || e.Model.GroupKey != "M/2" {
		t.Errorf("group key with a slash = %+v", e)
	}

	// The tracked listing reports its own cut; the model does not repeat it.
	// Unknown and malformed keys leave the rest intact, a repeat is dropped.
	bad := []string{"x", ":1", "ww:", "ww:none", "model:HERMES", "model:/x", "model:HERMES/", "model:" + lv + "/none"}
	entries := []watchEntry{{"ww:cut", at(1)}, {model, at(1)}, {"ww:cut", at(50)}}
	for _, k := range bad {
		entries = append(entries, watchEntry{k, at(1)})
	}
	v = w.watch(entries...)
	if got, want := eventList(v.Events), []string{"new " + model + " ww:new", "drop ww:cut ww:cut"}; !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	if len(v.Entries) != 2+len(bad) {
		t.Fatalf("entries = %+v", v.Entries)
	}
	for i, k := range bad {
		if e := v.Entries[2+i]; e.Key != k || e.Found || e.Item != nil || e.Model != nil {
			t.Errorf("%q = %+v, want found=false", k, e)
		}
	}
	drop := v.Events[1]
	if e := v.Entries[0]; !e.Found || e.Kind != "listing" || e.ThenTWD != 24000 || e.Item.PriceTWD != 18000 || !drop.Below || !drop.At.Equal(at(20)) {
		t.Errorf("listing entry = %+v, event %+v", e, drop)
	}
	// The figures are the listing page's own.
	var page struct {
		Item radar.Item `json:"item"`
	}
	if err := json.Unmarshal(w.do(http.MethodGet, "/api/listings/ww:cut", "").Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	page.Item.History = nil
	if !reflect.DeepEqual(page.Item, drop.Item) || !reflect.DeepEqual(page.Item, *v.Entries[0].Item) {
		t.Errorf("item differs from the listing page's:\n%+v\n%+v", page.Item, drop.Item)
	}

	// Tracked after the change, or in the future: nothing to report.
	for _, when := range []time.Time{at(30), time.Now().Add(48 * hour)} {
		v = w.watch(watchEntry{"ww:cut", when}, watchEntry{model, when})
		if len(v.Events) != 0 || v.Entries[0].At.After(time.Now()) {
			t.Errorf("at %v: %+v", when, v)
		}
	}

	if after, _ := w.st.Version(context.Background()); after != before {
		t.Errorf("store version %q → %q: the endpoint wrote", before, after)
	}
}

func TestWatchAPILimits(t *testing.T) {
	w := newWatchShop(t, hour)
	const at = `"at":"2026-12-12T03:00:00Z"`
	many := func(n int) string {
		var ks []string
		for i := range n {
			ks = append(ks, `{"key":"ww:`+strings.Repeat("1", i+1)+`",`+at+`}`)
		}
		return `{"entries":[` + strings.Join(ks, ",") + `]}`
	}
	for _, c := range []struct {
		name, body string
		code       int
	}{
		{"none", `{"entries":[]}`, 200},
		{"no field", `{}`, 200},
		{"max entries", many(maxWatchEntries), 200},
		{"too many entries", many(maxWatchEntries + 1), 400},
		{"empty key", `{"entries":[{"key":"",` + at + `}]}`, 400},
		{"longest key", `{"entries":[{"key":"` + strings.Repeat("k", maxWatchKey) + `",` + at + `}]}`, 200},
		{"long key", `{"entries":[{"key":"` + strings.Repeat("k", maxWatchKey+1) + `",` + at + `}]}`, 400},
		{"no at", `{"entries":[{"key":"ww:1"}]}`, 400},
		{"bad at", `{"entries":[{"key":"ww:1","at":"yesterday"}]}`, 400},
		{"not JSON", `entries`, 400},
		{"trailing data", `{"entries":[]} x`, 400},
		{"empty body", ``, 400},
		{"large body", `{"entries":[]` + strings.Repeat(" ", maxWatchBody) + `}`, 400},
	} {
		rec := w.do(http.MethodPost, "/api/watch", c.body)
		if rec.Code != c.code {
			t.Errorf("%s: code %d, want %d (%s)", c.name, rec.Code, c.code, rec.Body)
		}
		if c.code == 400 && !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("%s: body %s", c.name, rec.Body)
		}
	}
	if s := strings.TrimSpace(w.do(http.MethodPost, "/api/watch", `{"entries":[]}`).Body.String()); s != `{"entries":[],"events":[]}` {
		t.Errorf("empty = %s", s)
	}
	if rec := w.do(http.MethodGet, "/api/watch", ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET: code %d, want 404", rec.Code)
	}
}

// Its own bucket: a visitor over the watchlist limit can still ask a question,
// and the other way round.
func TestWatchRateLimit(t *testing.T) {
	s := testServer(t, &countingAdvisor{})
	s.ChatLimit, s.WatchLimit = NewClientLimiter(6, 1), NewClientLimiter(60, 2)
	h := s.Handler()
	post := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/watch", strings.NewReader(`{"entries":[]}`))
		req.RemoteAddr = ip + ":5000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for i := range 2 {
		if rec := post("203.0.113.7"); rec.Code != http.StatusOK {
			t.Fatalf("query %d within burst: %d %s", i, rec.Code, rec.Body)
		}
	}
	rec := post("203.0.113.7")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Errorf("over the limit: %d %s, Retry-After %q", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
	}
	if rec := post("198.51.100.2"); rec.Code != http.StatusOK {
		t.Errorf("another client: %d", rec.Code)
	}
	if rec := postChat(h, "203.0.113.7:5000", "", "愛馬仕"); rec.Code != http.StatusOK {
		t.Errorf("chat after a spent watch bucket: %d", rec.Code)
	}
}
