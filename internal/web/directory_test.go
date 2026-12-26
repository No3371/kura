package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/No3371/kura/internal/fx"
	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
	"github.com/No3371/kura/internal/store"
)

// marketServer is a server over an empty store, with a recorder of listings
// and a JSON getter.
func marketServer(t *testing.T) (st *store.Store, seen func(brand, code, name, id string, price int64, at time.Time), get func(string, any) string) {
	t.Helper()
	listing.RegisterScheme(listing.Scheme{Source: "wd", Name: "テスト", Shop: "テスト店", Graded: "店家鑑定",
		Grades: []listing.Grade{{Code: "A", Label: "ランクA", Short: "A", Rank: listing.RankA}}})
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	seen = func(brand, code, name, id string, price int64, at time.Time) {
		t.Helper()
		l := listing.Listing{Source: "wd", SourceID: id, URL: "u", Brand: brand, Title: "t" + id,
			ModelName: name, ModelCode: code, Grade: "A", Rank: listing.RankA, PriceJPY: price, ImageURL: "https://img/" + id + ".jpg"}
		if strings.HasPrefix(id, "nophoto") {
			l.ImageURL = "https://img/NowPrinting_L.jpg"
		}
		if _, err := st.RecordSeen(context.Background(), brand, l, at); err != nil {
			t.Fatal(err)
		}
	}
	fxc := &fx.Converter{Fallback: 0.2}
	h := (&Server{Store: st, Radar: &radar.Engine{Store: st, FX: fxc}, FX: fxc,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()
	get = func(path string, v any) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code %d: %s", path, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			t.Fatal(err)
		}
		return rec.Body.String()
	}
	return st, seen, get
}

type directoryBody struct {
	Total  int         `json:"total"`
	Models []modelTile `json:"models"`
}

func (d directoryBody) keys() (out []string) {
	for _, m := range d.Models {
		out = append(out, m.Brand+"/"+m.GroupKey)
	}
	return out
}

func TestDirectoryAPI(t *testing.T) {
	st, seen, get := marketServer(t)
	t0 := time.Now().Add(-30 * time.Hour).Truncate(time.Second)
	seen("LOUIS VUITTON", "M1", "アルマ", "nophoto-1", 100000, t0)
	seen("LOUIS VUITTON", "M1", "アルマ", "b", 120000, t0)
	seen("LOUIS VUITTON", "M1", "アルマ", "c", 140000, t0)
	seen("LOUIS VUITTON", "M2", "キーポル", "nophoto-2", 90000, t0)
	seen("HERMES", "M2", "ピコタン", "e", 500000, t0)
	seen("HERMES", "", "バーキン 30", "f", 2000000, t0)
	seen("HERMES", "GONE", "ケリー", "g", 3000000, t0)
	if _, err := st.MarkGone(context.Background(), "wd:g", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	const lv, he = "LOUIS VUITTON/", "HERMES/"
	for _, c := range []struct {
		qs    string
		total int
		keys  []string
	}{
		{"", 4, []string{lv + "M1", he + "M2", he + "name:バーキン30", lv + "M2"}},
		{"sort=nope", 4, []string{lv + "M1", he + "M2", he + "name:バーキン30", lv + "M2"}},
		{"sort=price_asc", 4, []string{lv + "M2", lv + "M1", he + "M2", he + "name:バーキン30"}},
		{"sort=price_desc", 4, []string{he + "name:バーキン30", he + "M2", lv + "M1", lv + "M2"}},
		{"brand=hermes", 2, []string{he + "M2", he + "name:バーキン30"}},
		{"limit=3", 4, []string{lv + "M1", he + "M2", he + "name:バーキン30"}},
		{"limit=3&offset=3", 4, []string{lv + "M2"}},
		{"offset=-5&limit=1", 4, []string{lv + "M1"}},
	} {
		var d directoryBody
		get("/api/directory?"+c.qs, &d)
		if d.Total != c.total || !slices.Equal(d.keys(), c.keys) {
			t.Errorf("%q: total %d %v, want %d %v", c.qs, d.Total, d.keys(), c.total, c.keys)
		}
	}
	for _, qs := range []string{"brand=nobody", "offset=99"} {
		var d directoryBody
		if body := get("/api/directory?"+qs, &d); !strings.Contains(body, `"models":[]`) {
			t.Errorf("%s: %s, want an empty array", qs, body)
		} else if qs == "brand=nobody" && d.Total != 0 {
			t.Errorf("unknown brand: total %d", d.Total)
		}
	}

	var d directoryBody
	get("/api/directory", &d)
	if m := d.Models[0]; m.ImageURL != "https://img/b.jpg" || m.MedianTWD != 24000 || m.Active != 3 || m.ModelName != "アルマ" {
		t.Errorf("tile = %+v", m)
	}
	if m := d.Models[3]; m.ImageURL != "" {
		t.Errorf("a model without photos shows %q", m.ImageURL)
	}
}

// Sold-derived days wait for enough history; the trend agrees everywhere.
func TestDirectoryDaysAndTrend(t *testing.T) {
	st, seen, get := marketServer(t)
	ctx := context.Background()
	now := time.Now().Truncate(time.Second)
	t0 := now.AddDate(0, 0, -10)
	onboard := func(at time.Time) {
		t.Helper()
		id, err := st.StartRun(ctx, "wd", "LOUIS VUITTON", at)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.FinishRun(ctx, store.Run{ID: id, FinishedAt: at.Add(time.Minute), Complete: true}); err != nil {
			t.Fatal(err)
		}
	}
	onboard(t0)
	seen("LOUIS VUITTON", "M1", "アルマ", "sold", 100000, t0.Add(24*time.Hour))
	if _, err := st.MarkGone(ctx, "wd:sold", t0.Add(72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	seen("LOUIS VUITTON", "M1", "アルマ", "a", 100000, now)
	var d directoryBody
	get("/api/directory", &d)
	if d.Models[0].MedianDaysToSell != nil {
		t.Error("days to sell stated after 9 days of history")
	}
	// 40 days of history, and twelve bags repriced 10% up inside the window.
	onboard(now.AddDate(0, 0, -40))
	for i := range 12 {
		seen("LOUIS VUITTON", "M1", "アルマ", fmt.Sprint("t", i), 100000, now.AddDate(0, 0, -39))
	}
	for i := range 12 {
		seen("LOUIS VUITTON", "M1", "アルマ", fmt.Sprint("t", i), 110000, now)
	}
	get("/api/directory", &d)
	if v := d.Models[0].MedianDaysToSell; v == nil || *v != 2 {
		t.Errorf("days to sell = %v, want 2", v)
	}
	var w []wantedModel
	get("/api/wanted", &w)
	var mp struct {
		Model radar.ModelStats `json:"model"`
	}
	get("/api/models/LOUIS%20VUITTON/M1", &mp)
	if mp.Model.Trend.State != "up" || len(w) != 1 || w[0].TrendPct == nil || *w[0].TrendPct != mp.Model.Trend.Pct {
		t.Errorf("trend: model page %+v, shelf %+v", mp.Model.Trend, w)
	}
}

func TestListingsByGroupAndDrops(t *testing.T) {
	_, seen, get := marketServer(t)
	t0 := time.Now().Add(-30 * time.Hour).Truncate(time.Second)
	seen("LOUIS VUITTON", "24/24", "アルマ", "a", 100000, t0)
	seen("LOUIS VUITTON", "24/24", "アルマ", "b", 110000, t0)
	seen("HERMES", "24/24", "ピコタン", "c", 500000, t0)
	seen("HERMES", "", "バーキン 30", "d", 2000000, t0)
	seen("LOUIS VUITTON", "24/24", "アルマ", "b", 105000, t0.Add(time.Hour)) // cut
	type body struct {
		Total     int          `json:"total"`
		Items     []radar.Item `json:"items"`
		GroupName *string      `json:"group_name"`
	}
	for _, c := range []struct{ brand, key, name string }{
		{"LOUIS VUITTON", "24/24", "アルマ"}, {"HERMES", "24/24", "ピコタン"}, {"HERMES", "name:バーキン30", "バーキン 30"},
	} {
		var b body
		get("/api/listings?"+url.Values{"brand": {c.brand}, "group": {c.key}}.Encode(), &b)
		var mp struct {
			Model radar.ModelStats `json:"model"`
		}
		get("/api/models/"+url.PathEscape(c.brand)+"/"+url.PathEscape(c.key), &mp)
		if b.Total == 0 || b.Total != mp.Model.Active || b.GroupName == nil || *b.GroupName != c.name {
			t.Errorf("%s %s: total %d name %v, model page says %d", c.brand, c.key, b.Total, b.GroupName, mp.Model.Active)
		}
	}
	// Named even when the other filters leave nothing; unnamed when unknown.
	var none, unknown, drops body
	get("/api/listings?brand=HERMES&group=24%2F24&max_twd=1", &none)
	if none.Total != 0 || none.GroupName == nil {
		t.Errorf("filtered-out group = %+v", none)
	}
	if get("/api/listings?brand=HERMES&group=NOPE", &unknown); unknown.Total != 0 || unknown.GroupName != nil {
		t.Errorf("unknown group = %+v", unknown)
	}
	if get("/api/listings?drops=1&sort=drop", &drops); drops.Total != 1 || drops.Items[0].ID != "wd:b" || drops.GroupName != nil {
		t.Errorf("drops = %+v", drops)
	}
}
