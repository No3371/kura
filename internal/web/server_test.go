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

	"github.com/No3371/kura/internal/advisor"
	"github.com/No3371/kura/internal/fx"
	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
	"github.com/No3371/kura/internal/store"
)

func TestNoCrawlAPI(t *testing.T) {
	ran := make(chan struct{}, 1)
	s := &Server{Crawl: func(context.Context) error { ran <- struct{}{}; return nil }, NoCrawlAPI: true,
		BaseCtx: context.Background(), Log: slog.New(slog.DiscardHandler)}
	if _, code, err := s.crawl(httptest.NewRequest(http.MethodPost, "/api/crawl", nil)); code != http.StatusForbidden || err == nil {
		t.Fatalf("POST /api/crawl with NoCrawlAPI: status %d err %v, want 403", code, err)
	}
	select {
	case <-ran:
		t.Fatal("crawl ran despite NoCrawlAPI")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestStaticRoutes(t *testing.T) {
	// Static routes never reach the store, radar or advisor.
	h := (&Server{}).Handler()
	cases := []struct {
		path, ctype, body string
		code              int
	}{
		{"/", "text/html", `id="main"`, 200},
		{"/browse", "text/html", `id="main"`, 200},
		{"/models", "text/html", `id="main"`, 200},
		{"/js/models.js", "javascript", "renderModels", 200},
		{"/js/search.js", "javascript", "k-search-icon", 200},
		{"/listing/brandoff:1", "text/html", `id="main"`, 200},
		{"/", "text/html", "找包顧問", 200},
		{"/js/app.js", "javascript", "", 200},
		{"/js/advisor.js", "javascript", "initAdvisor", 200},
		{"/js/member.js", "javascript", "signIn", 200},
		{"/js/notify.js", "javascript", "initNotify", 200},
		{"/js/watch.js", "javascript", "/api/watch", 200},
		{"/js/account.js", "javascript", "initAccount", 200},
		{"/js/pages.js", "javascript", "renderMethodology", 200},
		{"/advisor", "text/html", `id="main"`, 200},
		{"/js/advisorpage.js", "javascript", "renderAdvisor", 200},
		{"/methodology", "text/html", `id="main"`, 200},
		{"/pipeline", "text/html", `id="main"`, 200},
		{"/js/pipeline.js", "javascript", "renderPipeline", 200},
		{"/js/info.js", "javascript", "renderAbout", 200},
		{"/about", "text/html", `id="main"`, 200},
		{"/watchlist", "text/html", `id="main"`, 200},
		{"/settings", "text/html", `id="main"`, 200},
		{"/join", "text/html", `id="main"`, 200},
		{"/faq", "text/html", `id="main"`, 200},
		{"/contact", "text/html", `id="main"`, 200},
		{"/privacy", "text/html", `id="main"`, 200},
		{"/terms", "text/html", `id="main"`, 200},
		{"/", "text/html", "k-member", 200},
		{"/kura.css", "text/css", "--k-paper", 200},
		{"/favicon.ico", "image/", "", 200},
		{"/apple-touch-icon.png", "image/png", "", 200},
		{"/og.png", "image/png", "", 200},
		{"/", "text/html", `content="http://example.com/og.png"`, 200},
		{"/browse", "text/html", `content="http://example.com/browse"`, 200},
		{"/legacy/", "text/html", "AI 找包顧問", 200},
		{"/model/191502BZJ.04LU", "text/html", `id="main"`, 200},
		{"/model/CHANEL/name%3A%E3%83%9E%E3%83%88%E3%83%A9%E3%83%83%E3%82%BB", "text/html", `id="main"`, 200},
		{"/model/HERMES/name%3A24%2F24", "text/html", `id="main"`, 200},
		{"/dev/cards.html", "text/html", "", 200},
		{"/js/missing.js", "", "", 404},
		{"/js/missing", "", "", 404},
		{"/missing.png", "", "", 404},
		{"/js/", "", "", 404},
		{"/dev/", "", "", 404},
		{"/legacy", "", "", 301},
		{"/api/nope", "", "", 404},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code {
			t.Errorf("%s: code %d, want %d", c.path, rec.Code, c.code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, c.ctype) {
			t.Errorf("%s: Content-Type %q, want it to contain %q", c.path, ct, c.ctype)
		}
		if !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: body lacks %q", c.path, c.body)
		}
	}
}

func TestIndexOriginBehindProxy(t *testing.T) {
	h := (&Server{}).Handler()
	req := httptest.NewRequest(http.MethodGet, "/listing/brandoff:1", nil)
	req.Host = "kura.up.railway.app"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	for _, want := range []string{
		`content="https://kura.up.railway.app/og.png"`,
		`content="https://kura.up.railway.app/listing/brandoff:1"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
	if strings.Contains(body, "__ORIGIN__") || strings.Contains(body, "__URL__") {
		t.Error("placeholder left in index.html")
	}
}

// Shared /listing and /model links unfurl with the item's own tags; anything
// else, unknown ids included, keeps the site card.
func TestIndexItemPreview(t *testing.T) {
	listing.RegisterScheme(listing.Scheme{Source: "wg", Name: "テスト", Shop: "テスト店", Graded: "店家鑑定",
		Grades: []listing.Grade{{Code: "A", Label: "ランクA", Short: "A", Rank: listing.RankA}}})
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	seen := func(l listing.Listing) {
		t.Helper()
		if _, err := st.RecordSeen(context.Background(), "HERMES", l, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	photo := listing.Listing{Source: "wg", SourceID: "1", URL: "u", ImageURL: "https://shop.example/p/1.jpg?a=1&b=2",
		Brand: "HERMES", Title: "t", ModelName: `Birkin <30> & "Co"`, ModelCode: "OG1",
		Grade: "A", Rank: listing.RankA, PriceJPY: 1000000}
	seen(photo)
	pending := photo
	pending.SourceID, pending.ImageURL, pending.PriceJPY = "2", "https://shop.example/NowPrinting.jpg", 500000
	seen(pending) // same model, cheaper, no photo yet
	fxc := &fx.Converter{Fallback: 0.2}
	h := (&Server{Store: st, Radar: &radar.Engine{Store: st, FX: fxc}, FX: fxc,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()
	get := func(path string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "kura.up.railway.app"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	const name = `Birkin &lt;30&gt; &amp; &#34;Co&#34;`
	generic := []string{
		`<meta property="og:title" content="Kura 蔵 · 日本二手精品包價格雷達">`,
		`<meta property="og:image" content="https://kura.up.railway.app/og.png">`,
		`<meta property="og:image:width" content="1200">`,
		`<meta name="twitter:card" content="summary_large_image">`,
	}
	cases := []struct {
		path      string
		want, not []string
	}{
		{"/listing/wg:1", []string{
			`<title>` + name + ` · HERMES · Kura 蔵</title>`,
			`<meta property="og:title" content="HERMES ` + name + `">`,
			`<meta property="og:description" content="NT$200,000 · テスト店 ランクA">`,
			`<meta property="og:image" content="https://shop.example/p/1.jpg?a=1&amp;b=2">`,
			`<meta property="og:image:alt" content="` + name + ` 商品照片">`,
			`<meta name="twitter:card" content="summary">`,
			`<meta property="og:url" content="https://kura.up.railway.app/listing/wg:1">`,
		}, []string{`og:image:width`, `og:image:height`, `/og.png`}},
		// Photo pending: the item's words, the site card's picture.
		{"/listing/wg%3A2", []string{
			`<meta property="og:title" content="HERMES ` + name + `">`,
			`<meta property="og:description" content="NT$100,000 · テスト店 ランクA">`,
			generic[1], generic[2], generic[3],
		}, nil},
		// Cheapest first, but the photo is the first real one.
		{"/model/HERMES/OG1", []string{
			`<title>` + name + ` 型號 · HERMES · Kura 蔵</title>`,
			`<meta property="og:title" content="HERMES ` + name + `">`,
			`<meta property="og:description" content="在售 2 件，NT$100,000 起">`,
			`<meta property="og:image" content="https://shop.example/p/1.jpg?a=1&amp;b=2">`,
		}, []string{`og:image:width`}},
		{"/model/hermes/OG1", []string{`<meta property="og:title" content="HERMES ` + name + `">`}, nil},
		{"/listing/wg:nope", generic, nil},
		{"/model/HERMES/NOPE", generic, nil},
		{"/listing/wg:1/extra", generic, nil},
		{"/browse", generic, nil},
		{"/", generic, nil},
	}
	for _, c := range cases {
		body := get(c.path)
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: body lacks %s", c.path, w)
			}
		}
		for _, n := range c.not {
			if strings.Contains(body, n) {
				t.Errorf("%s: body still has %s", c.path, n)
			}
		}
	}
}

func TestOverviewMethod(t *testing.T) {
	listing.RegisterScheme(listing.Scheme{Source: "wo", Name: "テスト", Shop: "テスト店", Graded: "店家鑑定",
		Grades: []listing.Grade{{Code: "A", Label: "ランクA", Short: "A", Rank: listing.RankA}}})
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fxc := &fx.Converter{Fallback: 0.2}
	h := (&Server{Store: st, Radar: &radar.Engine{Store: st, FX: fxc}, FX: fxc, Advisor: &advisor.Mock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	if rec.Code != 200 {
		t.Fatalf("overview: code %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		Method struct {
			DealMinPct         float64 `json:"deal_min_pct"`
			AnomalyPct         float64 `json:"anomaly_pct"`
			MinComps           int     `json:"min_comps"`
			MinSoldHistoryDays int     `json:"min_sold_history_days"`
			DropDays           int     `json:"drop_days"`
			TrendDays          int     `json:"trend_days"`
			TrendMinListings   int     `json:"trend_min_listings"`
			TrendMinPct        float64 `json:"trend_min_pct"`
		} `json:"method"`
		Schemes []listing.Scheme `json:"schemes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	m := got.Method
	if m.DealMinPct != radar.DealMinPct || m.AnomalyPct != radar.AnomalyPct || m.MinComps != radar.MinComps ||
		m.MinSoldHistoryDays != int(radar.MinSoldHistory/(24*time.Hour)) ||
		m.DropDays != int(radar.DropWindow/(24*time.Hour)) || m.TrendDays != int(radar.TrendWindow/(24*time.Hour)) ||
		m.TrendMinListings != radar.TrendMinListings || m.TrendMinPct != radar.TrendMinPct {
		t.Errorf("method = %+v, want the radar's constants", m)
	}
	// The scheme registry is process-wide (other tests register theirs), so
	// assert membership rather than the whole list.
	found := false
	for _, s := range got.Schemes {
		found = found || (s.Source == "wo" && s.Shop == "テスト店" && len(s.Grades) == 1)
	}
	if !found {
		t.Errorf("schemes lack source wo: %+v", got.Schemes)
	}
}

func TestListingAPI(t *testing.T) {
	listing.RegisterScheme(listing.Scheme{Source: "wt", Name: "テスト", Shop: "テスト店", Graded: "店家鑑定",
		Grades: []listing.Grade{{Code: "A", Label: "ランクA", Short: "A", Rank: listing.RankA}}})
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	l := listing.Listing{Source: "wt", SourceID: "1", URL: "u", Brand: "HERMES", Title: "t",
		ModelCode: "c1", Grade: "A", Rank: listing.RankA, PriceJPY: 100000}
	if _, err := st.RecordSeen(context.Background(), "HERMES", l, time.Now()); err != nil {
		t.Fatal(err)
	}
	l2 := l
	l2.SourceID, l2.ModelCode = "2", "c/2"
	if _, err := st.RecordSeen(context.Background(), "HERMES", l2, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.SetImages(context.Background(), l.ID(), []string{"g1", "g2"}); err != nil {
		t.Fatal(err)
	}
	fxc := &fx.Converter{Fallback: 0.2}
	h := (&Server{Store: st, Radar: &radar.Engine{Store: st, FX: fxc}, FX: fxc,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/listings/wt:1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Item   radar.Item        `json:"item"`
		Model  *radar.ModelStats `json:"model"`
		Scheme *listing.Scheme   `json:"scheme"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Scheme == nil || body.Scheme.Shop != "テスト店" || body.Scheme.Grades[0].Short != "A" {
		t.Errorf("scheme = %+v", body.Scheme)
	}
	if h := body.Item.History; len(h) != 1 || h[0].PriceTWD != 20000 {
		t.Errorf("history = %+v", h)
	}
	if g := body.Item.Images; len(g) != 2 || g[0] != "g1" || g[1] != "g2" {
		t.Errorf("images = %v", g)
	}
	if body.Model == nil || len(body.Model.ByGrade) != 1 || body.Model.ByGrade[0].MedianTWD != 20000 {
		t.Errorf("model = %+v", body.Model)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/listings/wt:nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: code %d, want 404", rec.Code)
	}

	getList := func(qs string) (total int, ids []string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/listings?"+qs, nil))
		var lb struct {
			Total int          `json:"total"`
			Items []radar.Item `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &lb); err != nil {
			t.Fatal(err)
		}
		for _, it := range lb.Items {
			ids = append(ids, it.ID)
		}
		return lb.Total, ids
	}
	_, first := getList("sort=newest&limit=1")
	if total, second := getList("sort=newest&limit=1&offset=1"); total != 2 || len(second) != 1 || len(first) != 1 || second[0] == first[0] {
		t.Errorf("offset 1: total %d, pages %v / %v", total, first, second)
	}
	if total, past := getList("offset=9"); total != 2 || len(past) != 0 {
		t.Errorf("offset past end: total %d, items %v", total, past)
	}

	type modelBody struct {
		Model   radar.ModelStats `json:"model"`
		Items   []radar.Item     `json:"items"`
		Schemes []listing.Scheme `json:"schemes"`
	}
	getModel := func(path string) (int, modelBody) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var mb modelBody
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &mb); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code, mb
	}
	if code, mb := getModel("/api/models/HERMES/C1"); code != http.StatusOK {
		t.Errorf("model C1: code %d, want 200", code)
	} else if len(mb.Schemes) != 1 || mb.Schemes[0].Shop != "テスト店" || len(mb.Items) != 1 || mb.Model.Active != 1 {
		t.Errorf("model C1: schemes %+v, %d items, active %d", mb.Schemes, len(mb.Items), mb.Model.Active)
	}
	// An escaped "/" stays inside the key rather than splitting the path.
	if code, mb := getModel("/api/models/HERMES/C%2F2"); code != http.StatusOK {
		t.Errorf("model C/2: code %d, want 200", code)
	} else if len(mb.Items) != 1 || mb.Items[0].ID != "wt:2" {
		t.Errorf("model C/2: items %+v", mb.Items)
	}
	if code, _ := getModel("/api/models/HERMES/NOPE"); code != http.StatusNotFound {
		t.Errorf("unknown model: code %d, want 404", code)
	}
}

// A group spanning two shops returns both shops' ladders, ordered by source.
func TestModelSchemesPerShop(t *testing.T) {
	for _, src := range []string{"wy", "wx"} {
		listing.RegisterScheme(listing.Scheme{Source: src, Name: "テスト", Shop: map[string]string{"wx": "店X", "wy": "店Y"}[src],
			Graded: "店家鑑定", Grades: []listing.Grade{{Code: "A", Label: "ランクA", Rank: listing.RankA}}})
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, src := range []string{"wy", "wx"} {
		l := listing.Listing{Source: src, SourceID: "1", URL: "u", Brand: "HERMES", Title: "t",
			ModelCode: "SHARED1", Grade: "A", Rank: listing.RankA, PriceJPY: 100000}
		if _, err := st.RecordSeen(context.Background(), "HERMES", l, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	fxc := &fx.Converter{Fallback: 0.2}
	h := (&Server{Store: st, Radar: &radar.Engine{Store: st, FX: fxc}, FX: fxc,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/models/HERMES/SHARED1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d: %s", rec.Code, rec.Body)
	}
	var mb struct {
		Items   []radar.Item     `json:"items"`
		Schemes []listing.Scheme `json:"schemes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &mb); err != nil {
		t.Fatal(err)
	}
	var shops []string
	for _, sc := range mb.Schemes {
		shops = append(shops, sc.Shop)
	}
	if len(mb.Items) != 2 || !reflect.DeepEqual(shops, []string{"店X", "店Y"}) {
		t.Errorf("%d items, scheme shops %v, want 2 items and [店X 店Y]", len(mb.Items), shops)
	}
}
