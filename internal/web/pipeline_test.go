package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/No3371/kura/internal/advisor"
	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/store"
)

func TestRunExclusive(t *testing.T) {
	var ran []string
	s := testServer(t, nil)
	s.Crawl = func(context.Context) error { ran = append(ran, "crawl"); return nil }
	s.Refresh = func(ctx context.Context) error {
		ran = append(ran, "refresh")
		s.RunCrawl(ctx) // must not start inside a refresh
		return nil
	}
	s.crawling.Store(true)
	s.RunRefresh(context.Background())
	if len(ran) != 0 {
		t.Fatalf("ran %v while a crawl was in progress", ran)
	}
	s.crawling.Store(false)
	s.RunRefresh(context.Background())
	s.RunCrawl(context.Background())
	if len(ran) != 2 || ran[0] != "refresh" || ran[1] != "crawl" {
		t.Errorf("ran %v, want refresh then crawl", ran)
	}
}

// getJSON fetches path, decodes it into v and returns the raw body.
func getJSON(t *testing.T, s *Server, path string, wantCode int, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != wantCode {
		t.Fatalf("%s: code %d, want %d: %s", path, rec.Code, wantCode, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatal(err)
	}
	return rec.Body.String()
}

type pipelineBody struct {
	Crawling bool `json:"crawling"`
	Cadence  struct {
		FullS        int `json:"full_s"`
		RefreshS     int `json:"refresh_s"`
		RefreshPages int `json:"refresh_pages"`
	} `json:"cadence"`
	GoneAfterMissed int            `json:"gone_after_missed"`
	Shops           []pipelineShop `json:"shops"`
	Runs            []pipelineRun  `json:"runs"`
	Refreshes       []pipelineRun  `json:"refreshes"`
}

func TestPipelineAPI(t *testing.T) {
	listing.RegisterScheme(listing.Scheme{Source: "wp", Name: "テスト", Shop: "テスト店", Graded: "店家鑑定"})
	ctx := context.Background()
	s := testServer(t, &advisor.Mock{})
	s.Cadence = Cadence{Full: 24 * time.Hour, Refresh: time.Hour, RefreshPages: 2}
	t0 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	const secret = "http status 503 https://shop.example/x?token=1"
	add := func(refresh bool, source, target string, min int, finished, complete bool, errText string) {
		t.Helper()
		start := s.Store.StartRun
		if refresh {
			start = s.Store.StartRefresh
		}
		at := t0.Add(time.Duration(min) * time.Minute)
		id, err := start(ctx, source, target, at)
		if err != nil {
			t.Fatal(err)
		}
		if !finished {
			return
		}
		if err := s.Store.FinishRun(ctx, store.Run{ID: id, FinishedAt: at.Add(30 * time.Second), Pages: 1, Seen: 2, New: 3,
			PriceChanges: 4, Gone: 5, Complete: complete, Error: errText}); err != nil {
			t.Fatal(err)
		}
	}
	add(false, "wp", "HERMES", 0, true, true, "")
	add(false, "wp", "CHANEL", 1, true, false, "")
	add(false, "wp", "CELINE", 2, true, false, secret)
	add(false, "wp", "LOEWE", 3, true, false, `Get "https://shop.example/": context canceled`)
	add(false, "wp-old", "HERMES", 4, false, false, "")
	add(true, "wp", "HERMES", 5, true, false, "")
	add(true, "wp", "GOYARD", 6, false, false, "")

	statuses := func(runs []pipelineRun) string {
		var out []string
		for _, r := range runs {
			out = append(out, r.Status)
		}
		return strings.Join(out, " ")
	}
	var got pipelineBody
	body := getJSON(t, s, "/api/pipeline", 200, &got)
	if strings.Contains(body, "503") || strings.Contains(body, "shop.example") || strings.Contains(body, "canceled") {
		t.Errorf("stored crawl error leaked: %s", body)
	}
	if g, want := statuses(got.Runs), "interrupted interrupted failed partial complete"; g != want {
		t.Errorf("runs = %q, want %q", g, want)
	}
	if g, want := statuses(got.Refreshes), "interrupted refresh"; g != want {
		t.Errorf("refreshes = %q, want %q", g, want)
	}
	if c := got.Cadence; c.FullS != 86400 || c.RefreshS != 3600 || c.RefreshPages != 2 || got.GoneAfterMissed != store.GoneAfterMissedSweeps {
		t.Errorf("cadence = %+v, gone_after_missed %d", c, got.GoneAfterMissed)
	}
	if r := got.Runs[4]; r.Shop != "テスト店" || r.Brand != "HERMES" || r.Pages != 1 || r.Seen != 2 || r.New != 3 ||
		r.PriceChanges != 4 || r.Gone != 5 || !r.StartedAt.Equal(t0) || r.FinishedAt == nil {
		t.Errorf("oldest run = %+v", r)
	}
	if r := got.Runs[0]; r.Shop != "wp-old" || r.FinishedAt != nil {
		t.Errorf("newest run = %+v, want an unregistered source under its key, unfinished", r)
	}
	if len(got.Shops) != 2 {
		t.Fatalf("shops = %+v, want 2", got.Shops)
	}
	refreshed := t0.Add(5*time.Minute + 30*time.Second)
	if a := got.Shops[0]; a.Shop != "テスト店" || a.Brands != 4 || a.Failing != 1 ||
		a.LastRead == nil || !a.LastRead.Equal(refreshed) || a.LastFull == nil || !a.LastFull.Equal(t0.Add(90*time.Second)) {
		t.Errorf("shop = %+v, want 4 brands, 1 failing (an interruption is not a failure)", a)
	}
	if b := got.Shops[1]; b.LastRead != nil || b.LastFull != nil || b.Brands != 0 {
		t.Errorf("never-read shop = %+v", b)
	}

	s.crawling.Store(true) // only the newest unfinished run is the one in progress
	got = pipelineBody{}
	getJSON(t, s, "/api/pipeline", 200, &got)
	if !got.Crawling || !strings.HasPrefix(statuses(got.Refreshes), "running ") || !strings.HasPrefix(statuses(got.Runs), "interrupted ") {
		t.Errorf("while crawling: runs %q, refreshes %q", statuses(got.Runs), statuses(got.Refreshes))
	}
	s.crawling.Store(false)

	var ov struct {
		UpdatedAt *time.Time `json:"updated_at"`
		Runs      []store.Run
	}
	body = getJSON(t, s, "/api/overview", 200, &ov)
	if strings.Contains(body, "503") || strings.Contains(body, "shop.example") || strings.Contains(body, "canceled") {
		t.Errorf("overview leaked a stored crawl error: %s", body)
	}
	if ov.UpdatedAt == nil || !ov.UpdatedAt.Equal(refreshed) {
		t.Errorf("updated_at = %v, want %v", ov.UpdatedAt, refreshed)
	}
	if len(ov.Runs) != 7 || ov.Runs[4].Error != "讀取失敗" {
		t.Errorf("overview runs = %+v, want CELINE's error replaced", ov.Runs)
	}
}

func TestPipelineEmptyAndBroken(t *testing.T) {
	s := testServer(t, &advisor.Mock{})
	var got map[string]json.RawMessage
	getJSON(t, s, "/api/pipeline", 200, &got)
	for _, k := range []string{"shops", "runs", "refreshes"} {
		if string(got[k]) != "[]" {
			t.Errorf("empty store: %s = %s, want []", k, got[k])
		}
	}
	got = nil
	getJSON(t, s, "/api/overview", 200, &got)
	if string(got["updated_at"]) != "null" {
		t.Errorf("empty store: updated_at = %s, want null", got["updated_at"])
	}

	s.Store.Close()
	for _, path := range []string{"/api/pipeline", "/api/overview"} {
		var e map[string]string
		getJSON(t, s, path, 500, &e)
		if len(e) != 1 || e["error"] != "暫時無法讀取記錄" {
			t.Errorf("%s with a closed store: %v, want the fixed text only", path, e)
		}
	}
}
