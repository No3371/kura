package crawl

import (
	"context"
	"time"
)

// Schedule runs full crawls and first-pages refreshes one after another, in
// one goroutine.
// Rejected: a ticker each. A 1 h and a 24 h ticker fire at the same instant
// once a day; if the refresh starts first, the crawl finds one already running
// and is skipped, and nothing is marked sold for another day.
type Schedule struct {
	Every        time.Duration // between full crawls; 0 = never
	RefreshEvery time.Duration // between refreshes; 0 = never. Needs Every
	OnStart      bool          // one full crawl before anything else

	Crawl, Refresh func(context.Context)
}

// Run returns when ctx is done, or at once when nothing is left to run.
func (s Schedule) Run(ctx context.Context) {
	nextFull := time.Now().Add(s.Every)
	crawl := func() {
		s.Crawl(ctx)
		// Crawls that fell due while this one ran are dropped, not queued.
		for now := time.Now(); s.Every > 0 && !nextFull.After(now); {
			nextFull = nextFull.Add(s.Every)
		}
	}
	if s.OnStart {
		crawl()
	}
	if s.Every <= 0 {
		return
	}
	nextRefresh := time.Now().Add(s.RefreshEvery)
	for {
		// A tie goes to the full crawl, which reads everything a refresh would.
		full := s.RefreshEvery <= 0 || !nextRefresh.Before(nextFull)
		at := nextRefresh
		if full {
			at = nextFull
		}
		t := time.NewTimer(time.Until(at))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		if full {
			crawl()
		} else {
			s.Refresh(ctx)
		}
		nextRefresh = time.Now().Add(s.RefreshEvery)
	}
}
