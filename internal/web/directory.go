package web

import (
	"net/http"
	"slices"
	"strings"

	"github.com/No3371/kura/internal/radar"
)

const (
	directoryPage = 24
	directoryMax  = 100
)

// modelTile is one model as 大家都在找 and 型號目錄 draw it. Every figure is the
// model page's own, so a tile never disagrees with the page it links to.
type modelTile struct {
	Brand     string `json:"brand"`
	GroupKey  string `json:"group_key"`
	ModelName string `json:"model_name"`
	ModelCode string `json:"model_code,omitempty"`
	// ImageURL is a real photo of the model from one of its listings, or
	// empty when every listing still waits on the shop's photo.
	ImageURL  string `json:"image_url,omitempty"`
	MedianTWD int64  `json:"median_twd"`
	Active    int    `json:"active"`
	// MedianDaysToSell is withheld until SoldStatsReady, the gate every
	// sold-derived figure shares.
	MedianDaysToSell *float64 `json:"median_days_to_sell,omitempty"`
}

func (s *Server) modelTile(m radar.ModelStats) modelTile {
	t := modelTile{Brand: m.Brand, GroupKey: m.GroupKey, ModelName: m.ModelName, ModelCode: m.ModelCode,
		MedianTWD: s.FX.TWD(m.MedianJPY), Active: m.Active}
	if s.Radar.SoldStatsReady() {
		t.MedianDaysToSell = m.MedianDaysToSell
	}
	// As the model page: the stats' image can be the shop's placeholder.
	if _, items, ok := s.Radar.Model(m.Brand, m.GroupKey); ok {
		for _, it := range items {
			if !it.PhotoPending && it.ImageURL != "" {
				t.ImageURL = it.ImageURL
				break
			}
		}
	}
	return t
}

// directory is 型號目錄: every model with a listing in sale, one page at a time.
// Rejected: extending GET /api/models, whose bare array the legacy UI reads.
// Rejected: a days-to-sell sort — one sale can carry a model's median, so the
// top of that list would be noise.
func (s *Server) directory(r *http.Request) (any, int, error) {
	q := r.URL.Query()
	tiles := []modelTile{}
	brand := canonicalBrand(q.Get("brand"))
	if brand == "" && q.Get("brand") != "" { // "" would read as every brand
		return map[string]any{"total": 0, "models": tiles}, 0, nil
	}
	ms := slices.DeleteFunc(s.Radar.Models(brand, 0), func(m radar.ModelStats) bool { return m.Active == 0 })
	by := func(a, b radar.ModelStats) int { return b.Active - a.Active }
	switch q.Get("sort") {
	case "price_asc":
		by = func(a, b radar.ModelStats) int { return int(a.MedianJPY - b.MedianJPY) }
	case "price_desc":
		by = func(a, b radar.ModelStats) int { return int(b.MedianJPY - a.MedianJPY) }
	}
	slices.SortFunc(ms, func(a, b radar.ModelStats) int {
		if c := by(a, b); c != 0 {
			return c
		}
		if c := strings.Compare(a.Brand, b.Brand); c != 0 {
			return c
		}
		return strings.Compare(a.GroupKey, b.GroupKey)
	})
	total := len(ms)
	limit := int(intParam(r, "limit"))
	if limit <= 0 {
		limit = directoryPage
	}
	ms = ms[min(max(int(intParam(r, "offset")), 0), total):]
	for _, m := range ms[:min(limit, directoryMax, len(ms))] {
		tiles = append(tiles, s.modelTile(m))
	}
	return map[string]any{"total": total, "models": tiles}, 0, nil
}
