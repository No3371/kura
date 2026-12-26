package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/No3371/kura/internal/radar"
)

// POST /api/watch answers what became of the things a visitor tracks. The
// watchlist lives in the visitor's browser; its entries are read for this one
// response and neither stored nor logged. Rejected: a watchlist kept on the
// server — Kura has no users, and holding their picks would make it a
// user-data service. The browser sends only a key and when tracking began, no
// remembered price: a figure from the client could contradict the listing's
// own page.

const (
	maxWatchBody    = 64 << 10
	maxWatchEntries = 100
	// A model without a code is keyed by its name, at three bytes per Japanese
	// character, so this leaves room for well over a hundred of them.
	maxWatchKey    = 512
	maxWatchEvents = 50
)

type watchEntry struct {
	Key string    `json:"key"`
	At  time.Time `json:"at"`
}

type watchedModel struct {
	Brand         string `json:"brand"`
	GroupKey      string `json:"group_key"`
	ModelName     string `json:"model_name"`
	ModelCode     string `json:"model_code,omitempty"`
	ImageURL      string `json:"image_url"` // a real photo, or "" when no listing has one
	Active        int    `json:"active"`
	MinTWD        int64  `json:"min_twd"`
	MedianTWD     int64  `json:"median_twd"`
	ActiveThen    int    `json:"active_then"`
	MedianThenTWD int64  `json:"median_then_twd"`
	NewSince      int    `json:"new_since"`
}

type watchedEntry struct {
	Key     string        `json:"key"`
	Kind    string        `json:"kind"` // listing | model; "" for a key of neither shape
	Found   bool          `json:"found"`
	At      time.Time     `json:"at"`
	Item    *radar.Item   `json:"item,omitempty"`
	ThenTWD int64         `json:"then_twd,omitempty"`
	Model   *watchedModel `json:"model,omitempty"`
}

type watchEvent struct {
	Type  string     `json:"type"` // drop | gone | new | below
	Key   string     `json:"key"`  // the watchlist entry it is about
	At    time.Time  `json:"at"`
	Below bool       `json:"below"`
	Item  radar.Item `json:"item"`
}

type watchView struct {
	Entries []watchedEntry `json:"entries"`
	Events  []watchEvent   `json:"events"`
}

// modelKey is the model page's 追蹤 key (model.js trackKey); a listing's key is
// its id, so one watchlist holds both kinds.
func modelKey(brand, group string) string { return "model:" + brand + "/" + group }

// splitModelKey undoes modelKey. No brand contains a slash, group keys may.
func splitModelKey(key string) (brand, group string, ok bool) {
	rest, isModel := strings.CutPrefix(key, "model:")
	brand, group, cut := strings.Cut(rest, "/")
	return brand, group, isModel && cut && brand != "" && group != ""
}

// watchLimited turns away a client over WatchLimit before the index refresh or
// the body are touched.
func (s *Server) watchLimited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ip := clientIP(r, s.TrustProxy); s.WatchLimit != nil && !s.WatchLimit.Allow(ip) {
			s.Log.Info("watch rate limited")
			refuse(w, http.StatusTooManyRequests, "rate_limited", "查詢得太頻繁了，請稍等一下再試", s.WatchLimit.Wait(ip))
			return
		}
		next(w, r)
	}
}

func (s *Server) watch(r *http.Request) (any, int, error) {
	b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxWatchBody))
	if err != nil {
		return nil, http.StatusBadRequest, httpError{"request body unreadable or too large"}
	}
	var req struct {
		Entries []watchEntry `json:"entries"`
	}
	if err := json.Unmarshal(b, &req); err != nil {
		return nil, http.StatusBadRequest, httpError{`want {"entries":[{"key","at"}]} with RFC 3339 times`}
	}
	if len(req.Entries) > maxWatchEntries {
		return nil, http.StatusBadRequest, httpError{fmt.Sprintf("at most %d entries", maxWatchEntries)}
	}
	for _, en := range req.Entries {
		if en.Key == "" || len(en.Key) > maxWatchKey {
			return nil, http.StatusBadRequest, httpError{fmt.Sprintf("key must be 1 to %d bytes", maxWatchKey)}
		}
		if en.At.IsZero() {
			return nil, http.StatusBadRequest, httpError{"every entry needs at"}
		}
	}
	return s.watchSince(req.Entries), 0, nil
}

// watchSince reports each entry now and the events since it was tracked,
// newest first. A key Kura does not know is an entry with found=false, not an
// error: one stale key in a stored watchlist must not blank the whole list.
func (s *Server) watchSince(entries []watchEntry) watchView {
	v := watchView{Entries: []watchedEntry{}, Events: []watchEvent{}}
	now := s.now()
	seen := map[string]bool{}
	own := map[string]bool{} // listings with an event of their own
	var events []watchEvent
	for _, en := range entries {
		if seen[en.Key] {
			continue
		}
		seen[en.Key] = true
		if en.At.After(now) {
			en.At = now
		}
		out := watchedEntry{Key: en.Key, At: en.At}
		var evs []radar.WatchEvent
		if brand, group, ok := splitModelKey(en.Key); ok {
			out.Kind = "model"
			if m, ok := s.Radar.ModelSince(brand, group, en.At); ok {
				out.Found, out.Model, evs = true, watchedModelOf(m), m.Events
			}
		} else if src, id, ok := strings.Cut(en.Key, ":"); ok && src != "" && src != "model" && id != "" {
			out.Kind = "listing"
			if l, ok := s.Radar.ListingSince(en.Key, en.At); ok {
				out.Found, out.Item, out.ThenTWD, evs = true, &l.Item, l.ThenTWD, l.Events
				own[l.Item.ID] = len(evs) > 0
			}
		}
		v.Entries = append(v.Entries, out)
		for _, ev := range evs {
			events = append(events, watchEvent{Type: ev.Type, Key: en.Key, At: ev.At, Below: ev.Below, Item: ev.Item})
		}
	}
	for _, ev := range events {
		// The visitor tracks this listing as well, and its own entry already
		// reports the change; the model's notice would repeat it.
		if _, _, model := splitModelKey(ev.Key); model && ev.Type == "below" && own[ev.Item.ID] {
			continue
		}
		v.Events = append(v.Events, ev)
	}
	sort.SliceStable(v.Events, func(i, j int) bool {
		if !v.Events[i].At.Equal(v.Events[j].At) {
			return v.Events[i].At.After(v.Events[j].At)
		}
		return v.Events[i].Item.ID < v.Events[j].Item.ID
	})
	v.Events = v.Events[:min(len(v.Events), maxWatchEvents)]
	return v
}

func watchedModelOf(m radar.ModelSince) *watchedModel {
	return &watchedModel{Brand: m.Stats.Brand, GroupKey: m.Stats.GroupKey, ModelName: m.Stats.ModelName,
		ModelCode: m.Stats.ModelCode, ImageURL: m.ImageURL, Active: m.Stats.Active, MinTWD: m.MinTWD, MedianTWD: m.MedianTWD,
		ActiveThen: m.ActiveThen, MedianThenTWD: m.MedianThenTWD, NewSince: m.NewSince}
}
