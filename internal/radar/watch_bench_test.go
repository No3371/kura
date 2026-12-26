package radar

import (
	"fmt"
	"testing"
	"time"

	"github.com/No3371/kura/internal/store"
)

// The dearest request POST /api/watch can get: a hundred listings of the one
// biggest group among 15,000, every one a bargain only since dearer listings
// arrived, so each walks the group's history back to the limit.
func BenchmarkListingSince(b *testing.B) {
	var rows []store.Row
	for i := range 15000 {
		x := priced(fmt.Sprint(i), fmt.Sprint("M", i%300), 0, 0, 100000)
		if i < 2000 {
			x = priced(fmt.Sprint(i), "BIG", 0, 0, 90000)
		}
		if i >= 100 && i < 2000 && i%4 != 0 {
			at := day(2 + i%27).Add(time.Duration(i) * time.Minute)
			x.FirstSeen, x.PriceJPY, x.PriceHistory = at, 110000, []store.PricePoint{{At: at, PriceJPY: 110000}}
		}
		rows = append(rows, x)
	}
	e := engine(rows...)
	for b.Loop() {
		for i := range 100 {
			if l, _ := e.ListingSince(fmt.Sprint("t:", i), day(1)); len(l.Events) != 1 {
				b.Fatalf("listing %d: %d events, want 1", i, len(l.Events))
			}
		}
	}
}
