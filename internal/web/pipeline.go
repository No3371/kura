package web

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/store"
)

// Cadence is how often the scheduler reads the shops, as /pipeline states it.
type Cadence struct {
	Full, Refresh time.Duration // 0 = not scheduled
	RefreshPages  int
}

// pipelineRuns is how many runs of each mode /api/pipeline lists: with the
// default brands, a full crawl is 17 runs, so about the last two.
const pipelineRuns = 36

// Run states, as /api/pipeline reports them.
const (
	runRunning     = "running"
	runInterrupted = "interrupted"
	runFailed      = "failed"
	runRefresh     = "refresh"
	runComplete    = "complete"
	runPartial     = "partial"
)

type pipelineRun struct {
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Shop         string     `json:"shop"`
	Brand        string     `json:"brand"`
	Pages        int        `json:"pages"`
	Seen         int        `json:"seen"`
	New          int        `json:"new"`
	PriceChanges int        `json:"price_changes"`
	Gone         int        `json:"gone"`
	Status       string     `json:"status"`
}

type pipelineShop struct {
	Source   string     `json:"source"`
	Shop     string     `json:"shop"`
	Active   int        `json:"active"`
	LastRead *time.Time `json:"last_read"`
	LastFull *time.Time `json:"last_full"`
	Brands   int        `json:"brands"`
	Failing  int        `json:"failing"` // brands whose newest finished run failed
}

// pipeline reports how the shops are read: cadence, freshness and the crawl
// log. A stored crawl error is reduced to a status here and never sent: it
// carries shop URLs and transport details meant for the server log.
func (s *Server) pipeline(r *http.Request) (any, int, error) {
	v, err := s.pipelineData(r.Context())
	if err != nil {
		return s.logUnavailable("pipeline", err)
	}
	return v, 0, nil
}

// logUnavailable answers a failed crawl-log read. The text is fixed because the
// api wrapper sends an error's own text, here the driver's, to the client.
func (s *Server) logUnavailable(name string, err error) (any, int, error) {
	s.Log.Error(name, "err", err)
	return nil, http.StatusInternalServerError, httpError{"暫時無法讀取記錄"}
}

func (s *Server) pipelineData(ctx context.Context) (any, error) {
	full, err := s.Store.RunsByMode(ctx, store.ModeFull, pipelineRuns)
	if err != nil {
		return nil, err
	}
	refreshes, err := s.Store.RunsByMode(ctx, store.ModeRefresh, pipelineRuns)
	if err != nil {
		return nil, err
	}
	latest, err := s.Store.LatestRuns(ctx)
	if err != nil {
		return nil, err
	}
	states, err := s.Store.ShopStates(ctx)
	if err != nil {
		return nil, err
	}

	// Only the newest run can be the one in progress; an older unfinished one
	// was cut off by a restart.
	crawling := s.crawling.Load()
	var current int64
	for _, runs := range [][]store.Run{full, refreshes} {
		if crawling && len(runs) > 0 {
			current = max(current, runs[0].ID)
		}
	}
	view := func(runs []store.Run) []pipelineRun {
		out := []pipelineRun{}
		for _, r := range runs {
			out = append(out, pipelineRun{StartedAt: r.StartedAt, FinishedAt: timeOrNil(r.FinishedAt),
				Shop: shopName(r.Source), Brand: r.Target, Pages: r.Pages, Seen: r.Seen, New: r.New,
				PriceChanges: r.PriceChanges, Gone: r.Gone, Status: runStatus(r, r.ID == current)})
		}
		return out
	}

	brands, failing := map[string]int{}, map[string]int{}
	for _, r := range latest {
		brands[r.Source]++
		if runStatus(r, false) == runFailed {
			failing[r.Source]++
		}
	}
	shops := []pipelineShop{}
	for src, st := range states {
		shops = append(shops, pipelineShop{Source: src, Shop: shopName(src), Active: st.Active,
			LastRead: timeOrNil(st.LastRead), LastFull: timeOrNil(st.LastFull),
			Brands: brands[src], Failing: failing[src]})
	}
	slices.SortFunc(shops, func(a, b pipelineShop) int { return cmp.Compare(a.Source, b.Source) })

	return map[string]any{
		"crawling": crawling,
		"cadence": map[string]any{
			"full_s":        int(max(s.Cadence.Full, 0).Seconds()),
			"refresh_s":     int(max(s.Cadence.Refresh, 0).Seconds()),
			"refresh_pages": s.Cadence.RefreshPages,
		},
		"gone_after_missed": store.GoneAfterMissedSweeps,
		"shops":             shops,
		"runs":              view(full),
		"refreshes":         view(refreshes),
	}, nil
}

// runStatus names how a run ended. A sweep stopped by a shutdown stores a
// context error: that is an interruption, not the shop failing.
func runStatus(r store.Run, current bool) string {
	switch {
	case r.FinishedAt.IsZero() && current:
		return runRunning
	case r.FinishedAt.IsZero(), strings.Contains(r.Error, context.Canceled.Error()):
		return runInterrupted
	case r.Error != "":
		return runFailed
	case r.Mode == store.ModeRefresh:
		return runRefresh
	case r.Complete:
		return runComplete
	}
	return runPartial
}

// shopName is the shop's display name, or the source key when no adapter with
// that name is registered (rows left by a removed source).
func shopName(source string) string {
	if sc, ok := listing.SchemeFor(source); ok {
		return sc.Shop
	}
	return source
}

// timeOrNil makes an unset time null in JSON rather than year 1.
func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
