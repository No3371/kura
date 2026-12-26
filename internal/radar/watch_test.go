package radar

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/store"
)

// priced is a listing with an explicit price history: (day, price) pairs.
func priced(id, code string, firstDay int, pts ...int64) store.Row {
	r := row(id, code, listing.RankA, pts[len(pts)-1], firstDay)
	r.PriceHistory = nil
	for i := 0; i < len(pts); i += 2 {
		r.PriceHistory = append(r.PriceHistory, store.PricePoint{At: day(int(pts[i])), PriceJPY: pts[i+1]})
	}
	return r
}

func goneOn(r store.Row, n int) store.Row {
	r.Status, r.GoneAt = "gone", day(n)
	return r
}

// types lists events as "type id", with a trailing * when Below.
func types(evs []WatchEvent) string {
	s := ""
	for _, ev := range evs {
		s += ev.Type + " " + ev.Item.ID
		if ev.Below {
			s += "*"
		}
		s += ";"
	}
	return s
}

func TestListingSince(t *testing.T) {
	e := engine(
		priced("cut", "X", 0, 0, 120000, 5, 100000),
		priced("twice", "X2", 0, 0, 120000, 5, 110000, 8, 100000),
		priced("bounced", "X3", 0, 0, 120000, 5, 100000, 8, 115000),
		goneOn(priced("sold", "X4", 0, 0, 100000, 3, 90000), 6),
		// Went and came back: gone_at is cleared, the gap is not on record.
		priced("relisted", "X5", 0, 0, 100000),
	)
	for _, c := range []struct {
		id   string
		at   time.Time
		want string
		when time.Time
		then int64
	}{
		{"cut", day(4), "drop t:cut;", day(5), 24000},
		{"cut", day(5), "", time.Time{}, 20000},
		{"cut", day(9), "", time.Time{}, 20000},
		{"cut", day(-9), "drop t:cut;", day(5), 24000}, // before first_seen: from first_seen
		{"twice", day(4), "drop t:twice;", day(8), 24000},
		{"twice", day(6), "drop t:twice;", day(8), 22000},
		{"bounced", day(4), "", time.Time{}, 24000},
		{"sold", day(1), "gone t:sold;", day(6), 20000},
		{"sold", day(4), "gone t:sold;", day(6), 18000},
		{"sold", day(6), "", time.Time{}, 18000},
		{"relisted", day(1), "", time.Time{}, 20000},
	} {
		got, ok := e.ListingSince("t:"+c.id, c.at)
		if !ok || types(got.Events) != c.want || got.ThenTWD != c.then {
			t.Errorf("%s since %v = %q then %d (ok %v), want %q then %d", c.id, c.at, types(got.Events), got.ThenTWD, ok, c.want, c.then)
			continue
		}
		if c.want != "" && !got.Events[0].At.Equal(c.when) {
			t.Errorf("%s: At = %v, want %v", c.id, got.Events[0].At, c.when)
		}
		if got.Item.History != nil {
			t.Errorf("%s: history kept", c.id)
		}
	}
	if _, ok := e.ListingSince("t:none", day(1)); ok {
		t.Error("unknown id: ok = true")
	}
}

func TestListingSinceBelow(t *testing.T) {
	// x asks 100k throughout. Its comparables sit at 100k until dearer ones
	// arrive: with one more at day 10 the median is still 100k, the second (day 12)
	// moves it to 115k and x becomes a deal; day 14 raises it further.
	rows := []store.Row{
		priced("x", "M", 0, 0, 100000),
		priced("a", "M", 0, 0, 100000), priced("b", "M", 0, 0, 100000), priced("c", "M", 0, 0, 100000),
		priced("d", "M", 10, 10, 130000), priced("e", "M", 12, 12, 130000),
		priced("f", "M", 12, 12, 130000), priced("g", "M", 14, 14, 130000),
	}
	e := engine(rows...)
	if it, _, _ := e.Get("t:x"); !IsDeal(&it) {
		t.Fatalf("setup: x is not a deal: %+v", it.Fair)
	}
	before, _ := json.Marshal(e.items)
	got, _ := e.ListingSince("t:x", day(1))
	if types(got.Events) != "below t:x*;" || !got.Events[0].At.Equal(day(12)) {
		t.Errorf("since day 1 = %q %+v, want below at day 12", types(got.Events), got.Events)
	}
	if got, _ := e.ListingSince("t:x", day(13)); len(got.Events) != 0 {
		t.Errorf("already a deal at day 13: events = %q", types(got.Events))
	}
	if _, ok := e.ModelSince("LOUIS VUITTON", "M", day(1)); !ok {
		t.Fatal("model not found")
	}
	if after, _ := json.Marshal(e.items); string(after) != string(before) {
		t.Error("shared items changed by a query")
	}

	// Its own cut makes it a deal: one drop, flagged, not a second notice.
	rows[0] = priced("x", "M", 0, 0, 120000, 13, 90000)
	got, _ = engine(rows...).ListingSince("t:x", day(1))
	if types(got.Events) != "drop t:x*;" {
		t.Errorf("cut into a deal = %q", types(got.Events))
	}

	// A comparable that sold still counts, so its sale alone changes nothing.
	rows[0] = priced("x", "M", 0, 0, 100000)
	rows[4] = goneOn(rows[4], 15)
	got, _ = engine(rows...).ListingSince("t:x", day(1))
	if types(got.Events) != "below t:x*;" || !got.Events[0].At.Equal(day(12)) {
		t.Errorf("after a comparable sold = %q %+v", types(got.Events), got.Events)
	}
}

func TestModelSince(t *testing.T) {
	rows := []store.Row{
		priced("i1", "M", 0, 0, 100000), priced("i2", "M", 0, 0, 100000), priced("i3", "M", 0, 0, 100000),
		priced("cut", "M", 0, 0, 100000, 8, 80000),
		goneOn(priced("old", "M", 0, 0, 100000), 3),
		priced("n1", "M", 5, 5, 100000), priced("n2", "M", 6, 6, 100000), priced("n3", "M", 7, 7, 100000),
		priced("n4", "M", 9, 9, 80000),
		goneOn(priced("ns", "M", 6, 6, 100000), 9),
	}
	e := engine(rows...)
	got, ok := e.ModelSince("LOUIS VUITTON", "M", day(2))
	if !ok {
		t.Fatal("model not found")
	}
	if want := "new t:n4*;new t:n3;new t:n2;below t:cut*;"; types(got.Events) != want {
		t.Errorf("events = %q, want %q", types(got.Events), want)
	}
	if got.NewSince != 5 || got.ActiveThen != 5 || got.MedianThenTWD != 20000 || got.MinTWD != 16000 || got.MedianTWD != 20000 || got.Stats.Active != 8 {
		t.Errorf("figures = %+v", got)
	}
	// The initial catalogue is not a new arrival, however early t is.
	got, _ = e.ModelSince("LOUIS VUITTON", "M", day(-1))
	if got.NewSince != 5 || got.ActiveThen != 0 || got.MedianThenTWD != 0 {
		t.Errorf("before the first crawl = %+v", got)
	}
	if got, _ := e.ModelSince("LOUIS VUITTON", "M", day(20)); len(got.Events) != 0 || got.NewSince != 0 {
		t.Errorf("after everything = %+v", got)
	}
	if _, ok := e.ModelSince("LOUIS VUITTON", "none", day(2)); ok {
		t.Error("unknown model: ok = true")
	}
}

// A pair with no complete sweep: what a later scan finds is new, what the
// first scan that found stock took in is not, even when an earlier scan failed.
func TestAppearedWithoutOnboarding(t *testing.T) {
	at := func(id string, after time.Duration) store.Row {
		r := priced(id, "M", 0, 0, 100000)
		r.FirstSeen = day(1).Add(after)
		return r
	}
	rows := []store.Row{at("i1", time.Minute), at("i2", 5*time.Minute), at("later", 25*time.Hour)}
	scans := map[store.Pair][]time.Time{{Source: "t"}: {day(0), day(1), day(2)}} // day 0 found nothing
	got, _ := engineScans(nil, scans, rows...).ModelSince("LOUIS VUITTON", "M", day(0))
	if types(got.Events) != "new t:later;" || got.NewSince != 1 {
		t.Errorf("events = %q, NewSince %d; want only t:later", types(got.Events), got.NewSince)
	}
	got, _ = engineScans(nil, nil, rows...).ModelSince("LOUIS VUITTON", "M", day(0))
	if len(got.Events) != 0 {
		t.Errorf("no scan on record: events = %q, want none", types(got.Events))
	}
}

// The watchlist shows the model page's photo: the cheapest listing in sale
// that has a real one, a sold listing's only when none in sale does.
func TestModelSincePhoto(t *testing.T) {
	pic := func(r store.Row, url string) store.Row { r.ImageURL = url; return r }
	const none = "https://shop.example/NowPrinting_L.jpg"
	for _, c := range []struct {
		rows []store.Row
		want string
	}{
		{[]store.Row{pic(priced("a", "M", 0, 0, 300), "dear"), pic(priced("b", "M", 0, 0, 200), "cheap"), pic(priced("c", "M", 0, 0, 100), none)}, "cheap"},
		{[]store.Row{pic(goneOn(priced("a", "M", 0, 0, 100), 3), "sold"), pic(priced("b", "M", 0, 0, 200), "live")}, "live"},
		{[]store.Row{pic(goneOn(priced("a", "M", 0, 0, 100), 3), "sold"), pic(priced("b", "M", 0, 0, 200), none)}, "sold"},
		{[]store.Row{pic(priced("a", "M", 0, 0, 100), none)}, ""},
	} {
		if m, ok := engine(c.rows...).ModelSince("LOUIS VUITTON", "M", day(1)); !ok || m.ImageURL != c.want {
			t.Errorf("photo = %q (ok %v), want %q", m.ImageURL, ok, c.want)
		}
	}
}
