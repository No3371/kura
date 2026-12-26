package radar

import (
	"slices"
	"sort"
	"time"

	"github.com/No3371/kura/internal/store"
)

// What changed since a visitor began tracking a listing or a model, answered
// from what the crawl recorded and nothing else.
//
// "As of t" is a reconstruction, with limits: price points, first_seen and
// gone_at are kept, but a listing that went and came back has lost the gap
// (gone_at is cleared on relist), and a regrade or a model code learned later
// overwrites the old value. So the past is valued with today's grade and
// group. Amounts then and now both use the current FX rate: a difference is
// the shop's change, never the currency's.

const (
	// maxModelEvents caps the events one rule yields for one tracked model.
	maxModelEvents = 3
	// maxInstants bounds the walk back through a group's changes in dealSince.
	// Each instant revalues the listing against its group, and the caller is a
	// public endpoint.
	maxInstants = 64
)

// WatchEvent is one recorded change to something a visitor tracks.
type WatchEvent struct {
	Type  string    // drop | gone | new | below
	At    time.Time // when the crawl recorded it
	Below bool      // drop, new, below: the listing IsDeal now
	Item  Item      // History dropped
}

// ListingSince is a tracked listing now, and what happened to it since.
type ListingSince struct {
	Item    Item  // History dropped
	ThenTWD int64 // asking price when tracking began
	Events  []WatchEvent
}

// ModelSince is a tracked model now, and what happened to it since.
type ModelSince struct {
	Stats             ModelStats
	MinTWD, MedianTWD int64 // over active listings; 0 when none
	ActiveThen        int   // as of the tracked-at time
	MedianThenTWD     int64 // 0 when none was active then
	NewSince          int   // arrivals after it, sold ones included
	// ImageURL is the photo the model page shows: the cheapest active
	// listing's with a real one, else any listing's, else "". The stats' own
	// can be the shop's placeholder.
	ImageURL string
	Events   []WatchEvent
}

// markAppeared sets appeared on the items that are new arrivals: a shop's
// first catalogue was already on its shelves, so announcing it as 新上架 would
// flood every tracked model the day a shop is added.
//
// Pairs with a complete sweep use watched. Some brands never get one (a shop's
// list is longer than the page cap); for them, anything found by a scan later
// than the first one that found stock counts. Rejected: comparing with the
// pair's first scan start, which a failed first scan would set, making the
// whole catalogue of the second one new. A capped pair can still show old
// stock as new when it rises into the pages read (see watched); leaving those
// brands without any 新上架 is the alternative.
func markAppeared(items []*Item, rows []store.Row, onboarded map[store.Pair]time.Time, scans map[store.Pair][]time.Time) {
	pair := func(i int) store.Pair { return store.Pair{Source: rows[i].Source, Target: rows[i].Target} }
	// unknown: no scan on record covers the item, so nothing says whether it
	// was there from the start.
	unknown := func(i int) bool {
		starts := scans[pair(i)]
		return len(starts) == 0 || items[i].scanAt.Before(starts[0])
	}
	first := map[store.Pair]time.Time{}
	for i, it := range items {
		if unknown(i) {
			continue
		}
		if at, ok := first[pair(i)]; !ok || it.scanAt.Before(at) {
			first[pair(i)] = it.scanAt
		}
	}
	for i, it := range items {
		_, swept := onboarded[pair(i)]
		it.appeared = it.watched || (!swept && !unknown(i) && it.scanAt.After(first[pair(i)]))
	}
}

// ListingSince reports listing id and its changes after t. A t before Kura
// first saw the listing counts as that moment.
func (e *Engine) ListingSince(id string, t time.Time) (ListingSince, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	it, ok := e.byID[id]
	if !ok {
		return ListingSince{}, false
	}
	if t.Before(it.FirstSeen) {
		t = it.FirstSeen
	}
	out := ListingSince{Item: bare(it), ThenTWD: pointAt(it, t).PriceTWD}
	switch {
	case it.Status != "active":
		if it.GoneAt != nil && it.GoneAt.After(t) {
			out.Events = append(out.Events, WatchEvent{Type: "gone", At: *it.GoneAt, Item: out.Item})
		}
	case it.Drop != nil && it.Drop.At.After(t):
		out.Events = append(out.Events, WatchEvent{Type: "drop", At: it.Drop.At, Below: IsDeal(it), Item: out.Item})
	default:
		if at, ok := e.dealSince(it, t); ok {
			out.Events = append(out.Events, WatchEvent{Type: "below", At: at, Below: true, Item: out.Item})
		}
	}
	return out, true
}

// ModelSince reports one model and its changes after t: new arrivals, and
// listings already there at t whose price cut left them below market.
func (e *Engine) ModelSince(brand, group string, t time.Time) (ModelSince, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	g, ok := e.groups[groupID(brand, group)]
	if !ok {
		return ModelSince{}, false
	}
	out := ModelSince{Stats: e.stats(g)}
	out.MinTWD, out.MedianTWD = e.FX.TWD(out.Stats.MinJPY), e.FX.TWD(out.Stats.MedianJPY)

	var then []float64
	was := asOf(t)
	for _, it := range g {
		if jpy, gone, ok := was(it); ok && gone == nil {
			then = append(then, float64(jpy))
		}
	}
	out.ActiveThen, out.MedianThenTWD = len(then), e.FX.TWD(int64(median(then)))

	var arrived, cut []*Item
	var photo *Item
	for _, it := range g {
		if !it.PhotoPending && (photo == nil || shownBefore(it, photo)) {
			photo = it
		}
		switch after := it.FirstSeen.After(t); {
		case after && it.appeared:
			out.NewSince++
			if it.Status == "active" {
				arrived = append(arrived, it)
			}
		case !after && it.Status == "active" && it.Drop != nil && it.Drop.At.After(t) && IsDeal(it):
			cut = append(cut, it)
		}
	}
	if photo != nil {
		out.ImageURL = photo.ImageURL
	}
	sort.Slice(arrived, func(i, j int) bool { return e.newer(arrived[i], arrived[j]) })
	sort.Slice(cut, func(i, j int) bool {
		if !cut[i].Drop.At.Equal(cut[j].Drop.At) {
			return cut[i].Drop.At.After(cut[j].Drop.At)
		}
		return cut[i].ID < cut[j].ID
	})
	for _, it := range arrived[:min(len(arrived), maxModelEvents)] {
		out.Events = append(out.Events, WatchEvent{Type: "new", At: it.FirstSeen, Below: IsDeal(it), Item: bare(it)})
	}
	for _, it := range cut[:min(len(cut), maxModelEvents)] {
		out.Events = append(out.Events, WatchEvent{Type: "below", At: it.Drop.At, Below: true, Item: bare(it)})
	}
	return out, true
}

// dealSince reports when it became a deal, for a listing that is one now and
// was not at t: the earliest recorded change in its group from which it has
// stayed one. Past maxInstants changes it is the earliest one checked.
func (e *Engine) dealSince(it *Item, t time.Time) (time.Time, bool) {
	if !IsDeal(it) {
		return time.Time{}, false
	}
	group := e.groups[groupID(it.Brand, it.GroupKey)]
	if e.wasDeal(it, group, t) {
		return time.Time{}, false
	}
	var instants []time.Time
	add := func(at time.Time) {
		if at.After(t) {
			instants = append(instants, at)
		}
	}
	for _, c := range group {
		add(c.FirstSeen)
		if c.GoneAt != nil {
			add(*c.GoneAt)
		}
		for _, p := range c.History {
			add(p.At)
		}
	}
	slices.SortFunc(instants, func(a, b time.Time) int { return b.Compare(a) })
	instants = slices.CompactFunc(instants, time.Time.Equal)
	var since time.Time
	for _, at := range instants[:min(len(instants), maxInstants)] {
		if !e.wasDeal(it, group, at) {
			break
		}
		since = at
	}
	return since, !since.IsZero()
}

// wasDeal applies IsDeal to it as of t. The comparable window is measured from
// the index's build time, as the current valuation's was, so the newest
// instant reproduces that valuation and a comparable merely ageing out is not
// read as a change.
func (e *Engine) wasDeal(it *Item, group []*Item, t time.Time) bool {
	return !it.FirstSeen.After(t) && e.value(it, group, e.builtAt, asOf(t)).isDeal()
}

// asOf reads listings as they stood at t. Rejected: cloning the group with its
// old prices filled in — dealSince reads a group up to maxInstants times per
// entry, and copying whole items made that most of a request's cost.
func asOf(t time.Time) standing {
	return func(it *Item) (int64, *time.Time, bool) {
		gone := it.GoneAt
		if gone != nil && gone.After(t) {
			gone = nil
		}
		return pointAt(it, t).PriceJPY, gone, !it.FirstSeen.After(t)
	}
}

// pointAt is the last asking price recorded at or before t, or the first one
// when t precedes them all. Its TWD is the index's own conversion, as in
// Item.PriceTWD: converting again here could use a newer rate and show a price
// change the shop never made.
func pointAt(it *Item, t time.Time) PricePoint {
	if len(it.History) == 0 {
		return PricePoint{At: it.FirstSeen, PriceJPY: it.PriceJPY, PriceTWD: it.PriceTWD}
	}
	p := it.History[0]
	for _, h := range it.History[1:] {
		if h.At.After(t) {
			break
		}
		p = h
	}
	return p
}

// bare copies an item without its price history, as Search does: a list
// states current figures, and the listing's page fetches the history itself.
func bare(it *Item) Item {
	c := *it
	c.History = nil
	return c
}
