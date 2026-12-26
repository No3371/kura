package advisor

import (
	"context"
	"regexp"
	"strings"
)

// Switch puts a rule-based stand-in behind a key-backed advisor: a turn whose
// ctx carries WithDemo is answered by Demo, every other one by Primary. The
// web layer sets it once the day's AI turns are spent.
//
// It belongs inside Gated, never around it. Rejected: a second Gated around
// the Mock — it would keep its own strike record, so the switch would lift a
// running cooldown. Rejected: the Mock outside any gate — abusive turns would
// stop counting toward a ban as soon as the budget ran out.
type Switch struct {
	Primary Advisor
	Demo    *Mock
}

// Mode and Unwrap follow Primary, so BaseMode names the configured backend.
func (s *Switch) Mode() string    { return s.Primary.Mode() }
func (s *Switch) Unwrap() Advisor { return s.Primary }

var refRe = regexp.MustCompile(`\[\[([a-z]+:[\w-]+)\]\]`)

// Chat runs the turn. After a finished Primary turn the Demo learns which
// listings the reply cited, so 「第二個呢」 still points at something on the
// turn that crosses the budget.
func (s *Switch) Chat(ctx context.Context, sessionID, message string, emit func(Event)) error {
	if on, _ := ctx.Value(demoKey{}).(bool); on {
		return s.Demo.Chat(ctx, sessionID, message, emit)
	}
	var text strings.Builder
	err := s.Primary.Chat(ctx, sessionID, message, func(ev Event) {
		if ev.Type == "text" {
			text.WriteString(ev.Text)
		}
		emit(ev)
	})
	if err != nil {
		return err
	}
	var ids []string
	for _, m := range refRe.FindAllStringSubmatch(text.String(), -1) {
		ids = append(ids, m[1])
	}
	s.Demo.Remember(sessionID, ids)
	return nil
}

type demoKey struct{}

// WithDemo marks a turn to be answered by a Switch's Demo.
func WithDemo(ctx context.Context) context.Context { return context.WithValue(ctx, demoKey{}, true) }

func unwrap(a Advisor) (Advisor, bool) {
	u, ok := a.(interface{ Unwrap() Advisor })
	if !ok {
		return nil, false
	}
	return u.Unwrap(), true
}

// HasDemo reports whether a has a Switch, so a WithDemo turn has somewhere
// to go.
func HasDemo(a Advisor) bool {
	for ok := true; ok; a, ok = unwrap(a) {
		if _, sw := a.(*Switch); sw {
			return true
		}
	}
	return false
}

// Remembers reports whether the backend answering this session's next turn
// (the Demo when demo is set) holds an earlier turn of it. A backend that
// cannot tell counts as remembering: the panel turns false into a notice that
// the conversation was lost, which must never be a guess.
func Remembers(a Advisor, session string, demo bool) bool {
	for {
		if sw, ok := a.(*Switch); ok && demo {
			return sw.Demo.remembers(session)
		}
		inner, ok := unwrap(a)
		if !ok {
			break
		}
		a = inner
	}
	if r, ok := a.(interface{ remembers(string) bool }); ok {
		return r.remembers(session)
	}
	return true
}
