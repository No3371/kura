package advisor

import (
	"context"
	"sync"
	"time"
)

// maxTurns is how many committed turns a session replays. Every turn resends
// the whole history, so without a cap one session's cost per turn keeps
// growing; older turns are dropped whole, never splitting a tool call from
// its result.
const maxTurns = 10

// conversation is one chat session's history in a provider's message type.
type conversation[M any] struct {
	mu       sync.Mutex // one in-flight turn per session
	messages []M
	turns    []int // index in messages where each committed turn starts
	used     time.Time
}

// sessionLockWait is how long a new turn waits for the session's previous one;
// a variable so tests need not wait it out.
var sessionLockWait = 2 * time.Second

// lock takes the session for one turn, or reports false if another turn still
// holds it after sessionLockWait or once ctx ends. Rejected: a bare TryLock —
// a shopper who stops a reply and asks again at once arrives while the
// cancelled turn is still rolling back, and would be told to wait for a reply
// they just stopped.
func (s *conversation[M]) lock(ctx context.Context) bool {
	deadline := time.Now().Add(sessionLockWait)
	for !s.mu.TryLock() {
		if !time.Now().Before(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
	return true
}

// commit records a finished turn that began at messages[start] and drops the
// oldest turns beyond maxTurns. A turn starts with the shopper's message, so
// the trimmed history still opens with a user message.
func (s *conversation[M]) commit(start int) {
	s.turns = append(s.turns, start)
	if len(s.turns) <= maxTurns {
		return
	}
	cut := s.turns[len(s.turns)-maxTurns]
	// Copy rather than reslice, so the dropped turns are freed.
	s.messages = append([]M(nil), s.messages[cut:]...)
	s.turns = s.turns[len(s.turns)-maxTurns:]
	for i := range s.turns {
		s.turns[i] -= cut
	}
}

// sessionStore keeps up to maxSessions conversations in memory, evicting the
// least recently used; the zero value is ready to use.
type sessionStore[M any] struct {
	mu sync.Mutex
	m  map[string]*conversation[M]
}

func (st *sessionStore[M]) get(id string) *conversation[M] {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.m == nil {
		st.m = map[string]*conversation[M]{}
	}
	s, ok := st.m[id]
	if !ok {
		if len(st.m) >= maxSessions {
			st.evictOldest()
		}
		s = &conversation[M]{}
		st.m[id] = s
	}
	s.used = time.Now()
	return s
}

// has reports whether the session holds a committed turn. It never creates or
// refreshes one. A session whose turn is still in flight counts as held.
func (st *sessionStore[M]) has(id string) bool {
	st.mu.Lock()
	s, ok := st.m[id]
	st.mu.Unlock()
	if !ok {
		return false
	}
	if !s.mu.TryLock() {
		return true
	}
	defer s.mu.Unlock()
	return len(s.turns) > 0
}

func (st *sessionStore[M]) evictOldest() {
	var oldest string
	var at time.Time
	for id, s := range st.m {
		if oldest == "" || s.used.Before(at) {
			oldest, at = id, s.used
		}
	}
	delete(st.m, oldest)
}
