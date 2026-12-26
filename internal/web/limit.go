package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// ClientLimiter is a token bucket per client IP, for the two POSTs any visitor
// can send. Content classification cannot stop a flood of harmless-looking
// chat turns, and every turn spends advisor tokens, so turns are rate-limited
// before anything else looks at them; a watchlist query spends none, but
// valuing a hundred listings as they once stood is the dearest read there is. A ~40-line map stands in for golang.org/x/time/rate,
// which would add a dependency for one call site.
type ClientLimiter struct {
	rate  float64 // tokens per second
	burst float64

	mu      sync.Mutex
	clients map[string]*bucket
	swept   time.Time
	now     func() time.Time // for tests; nil = time.Now
}

type bucket struct {
	tokens float64
	at     time.Time
}

// sweepAt is the client count above which idle buckets are dropped (at most
// once a minute), so a scan from many addresses cannot grow the map forever.
const sweepAt = 4096

// NewClientLimiter allows perMinute requests per client, with bursts up to burst.
func NewClientLimiter(perMinute, burst int) *ClientLimiter {
	return &ClientLimiter{rate: float64(perMinute) / 60, burst: float64(max(burst, 1)), clients: map[string]*bucket{}}
}

// Allow takes one token from client's bucket, reporting whether it had one.
func (l *ClientLimiter) Allow(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := clockNow(l.now)
	b, ok := l.clients[client]
	if !ok {
		if len(l.clients) >= sweepAt && now.Sub(l.swept) > time.Minute {
			l.sweep(now)
		}
		b = &bucket{tokens: l.burst, at: now}
		l.clients[client] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.at).Seconds()*l.rate)
	b.at = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Wait is how long until client's bucket holds a token again; 0 if it does now.
// It takes nothing.
func (l *ClientLimiter) Wait(client string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.clients[client]
	if !ok {
		return 0
	}
	tokens := b.tokens + clockNow(l.now).Sub(b.at).Seconds()*l.rate
	if tokens >= 1 {
		return 0
	}
	return time.Duration((1 - tokens) / l.rate * float64(time.Second))
}

// clockNow reads a test clock when one is set.
func clockNow(now func() time.Time) time.Time {
	if now != nil {
		return now()
	}
	return time.Now()
}

// sweep drops buckets that have refilled: a full bucket and a missing one
// behave the same.
func (l *ClientLimiter) sweep(now time.Time) {
	for k, b := range l.clients {
		if b.tokens+now.Sub(b.at).Seconds()*l.rate >= l.burst {
			delete(l.clients, k)
		}
	}
	l.swept = now
}

// TurnBudget caps POST /api/chat turns across every client per Taiwan
// calendar day. Per-IP limits bound one visitor; this bounds the advisor's
// whole daily spend, whoever and however many send the turns.
type TurnBudget struct {
	max int

	mu   sync.Mutex
	day  string
	used int
	now  func() time.Time // for tests; nil = time.Now
}

// NewTurnBudget allows perDay turns per day.
func NewTurnBudget(perDay int) *TurnBudget {
	return &TurnBudget{max: perDay}
}

// Take spends one turn of today's budget, reporting whether any was left.
func (b *TurnBudget) Take() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.spent() {
		return false
	}
	b.used++
	return true
}

// Spent reports whether today's budget is used up, taking nothing.
func (b *TurnBudget) Spent() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.spent()
}

// spent starts a new count when the Taiwan calendar day has changed.
func (b *TurnBudget) spent() bool {
	if day := clockNow(b.now).In(taipei).Format(time.DateOnly); day != b.day {
		b.day, b.used = day, 0
	}
	return b.used >= b.max
}

// clientIP is the key the limiter and the ban list use. Behind a proxy
// (trustProxy) it is the last X-Forwarded-For hop, the one the proxy itself
// appended; earlier hops are whatever the client sent. Without a proxy the
// header is ignored, since any client could set it to dodge its own bucket.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if vs := r.Header.Values("X-Forwarded-For"); len(vs) > 0 {
			hops := strings.Split(vs[len(vs)-1], ",")
			if ip := strings.TrimSpace(hops[len(hops)-1]); ip != "" {
				return clientKey(ip)
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return clientKey(r.RemoteAddr)
	}
	return clientKey(host)
}

// clientKey keys an IPv6 client by its /64: one subscriber usually holds a
// whole /64 and can rotate addresses inside it at will, so a per-address key
// would hand them a fresh bucket, and a clean ban record, per request. IPv4
// (and IPv4-mapped IPv6) addresses stay as they are.
func clientKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Unmap().Is4() {
		return ip
	}
	p, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}
