package crawl

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// runSchedule runs s for d of fake time and returns what ran and when, each
// job taking the given time.
func runSchedule(t *testing.T, s Schedule, d, crawlTakes, refreshTakes time.Duration) []string {
	t.Helper()
	var log []string
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		job := func(name string, takes time.Duration) func(context.Context) {
			return func(ctx context.Context) {
				log = append(log, fmt.Sprint(name, " ", time.Since(start)))
				select {
				case <-time.After(takes):
				case <-ctx.Done():
				}
			}
		}
		s.Crawl, s.Refresh = job("full", crawlTakes), job("refresh", refreshTakes)
		ctx, cancel := context.WithTimeout(t.Context(), d)
		defer cancel()
		s.Run(ctx) // a Run that ignored ctx would deadlock the bubble or never return
	})
	return log
}

func TestScheduleFullCrawlWinsTies(t *testing.T) {
	got := runSchedule(t, Schedule{Every: 24 * time.Hour, RefreshEvery: time.Hour, OnStart: true},
		25*time.Hour+30*time.Minute, 0, 0)
	var want []string
	want = append(want, "full 0s")
	for h := 1; h < 24; h++ {
		want = append(want, fmt.Sprint("refresh ", time.Duration(h)*time.Hour))
	}
	want = append(want, "full 24h0m0s", "refresh 25h0m0s")
	if !slices.Equal(got, want) {
		t.Errorf("ran %v\nwant %v", got, want)
	}
}

func TestScheduleFullCrawlNeverSkipped(t *testing.T) {
	// The second refresh starts at 2h20m and is still running at 3h, when the
	// full crawl falls due.
	got := runSchedule(t, Schedule{Every: 3 * time.Hour, RefreshEvery: 40 * time.Minute},
		4*time.Hour, 10*time.Minute, time.Hour)
	want := []string{"refresh 40m0s", "refresh 2h20m0s", "full 3h20m0s"}
	if !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
}

func TestScheduleLongCrawlDropsMissed(t *testing.T) {
	got := runSchedule(t, Schedule{Every: time.Hour, OnStart: true}, 5*time.Hour, 150*time.Minute, 0)
	want := []string{"full 0s", "full 3h0m0s"}
	if !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
}

func TestScheduleOff(t *testing.T) {
	const day = 24 * time.Hour
	for _, c := range []struct {
		name string
		s    Schedule
		want []string
	}{
		{"nothing", Schedule{}, nil},
		{"on start only", Schedule{OnStart: true, RefreshEvery: time.Hour}, []string{"full 0s"}},
		{"no refresh", Schedule{Every: day}, []string{"full 24h0m0s", "full 48h0m0s"}},
	} {
		if got := runSchedule(t, c.s, 50*time.Hour, 0, 0); !slices.Equal(got, c.want) {
			t.Errorf("%s: ran %v, want %v", c.name, got, c.want)
		}
	}
}
