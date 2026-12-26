package advisor

import (
	"context"
	"slices"
	"testing"
	"time"
)

// Each turn here is "u<n>" plus one or two replies; commit must keep the last
// maxTurns turns whole, starting at a user message.
func TestCommitKeepsLastTurns(t *testing.T) {
	var s conversation[string]
	for n := range maxTurns + 3 {
		start := len(s.messages)
		s.messages = append(s.messages, "u"+string(rune('a'+n)), "a")
		if n%2 == 0 {
			s.messages = append(s.messages, "tool")
		}
		s.commit(start)
	}
	if len(s.turns) != maxTurns {
		t.Fatalf("turns = %d, want %d", len(s.turns), maxTurns)
	}
	if s.turns[0] != 0 || s.messages[0] != "u"+string(rune('a'+3)) {
		t.Fatalf("history starts at %v (turns %v), want the 4th turn's user message", s.messages[0], s.turns)
	}
	for _, i := range s.turns {
		if s.messages[i][0] != 'u' {
			t.Fatalf("turn index %d points at %q", i, s.messages[i])
		}
	}
	if !slices.IsSorted(s.turns) {
		t.Fatalf("turns out of order: %v", s.turns)
	}
}

func TestSessionLockWaits(t *testing.T) {
	defer func(d time.Duration) { sessionLockWait = d }(sessionLockWait)
	sessionLockWait = 120 * time.Millisecond
	var s conversation[string]
	s.mu.Lock()
	if s.lock(context.Background()) {
		t.Fatal("took a session another turn still holds")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if s.lock(ctx) {
		t.Fatal("took a held session for a cancelled turn")
	}
	// A stopped turn still rolling back lets go shortly.
	sessionLockWait = 5 * time.Second
	time.AfterFunc(60*time.Millisecond, s.mu.Unlock)
	if !s.lock(context.Background()) {
		t.Fatal("gave up on a session freed within the wait")
	}
}

func TestSessionStoreHas(t *testing.T) {
	var st sessionStore[string]
	if st.has("s") || len(st.m) != 0 {
		t.Fatal("an unknown session is held, or was created by asking")
	}
	s := st.get("s")
	if st.has("s") {
		t.Error("a session with no finished turn is held")
	}
	s.mu.Lock()
	if !st.has("s") {
		t.Error("a session with a turn in flight is not held")
	}
	s.mu.Unlock()
	s.messages = append(s.messages, "u")
	s.commit(0)
	if !st.has("s") {
		t.Error("a session with a finished turn is not held")
	}
}
