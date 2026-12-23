package hosttest

import (
	"encoding/json"
	"testing"
)

// Rounds is a host that runs a plugin's own calls ([plugin.Handle]: a
// route's, a receive's) in rounds of host calls.
type Rounds interface {
	// Handled runs the reference plugin's call [CallRounds] for as, with
	// the request in: the host passes CallRounds, as the call's name, to
	// the same code that runs the plugin's routes' and receives' calls,
	// its rounds included, each host call made as as. It answers the
	// plugin's last answer, or ok false when the call failed. Over the
	// socket the runtime keeps every round's answers; a host that runs
	// calls on the command line sends them all. A host with more than one
	// path that runs a plugin's own calls runs the check through each.
	Handled(tb testing.TB, as Viewer, in json.RawMessage) (out json.RawMessage, ok bool)
}

// rounds checks a host gives a plugin's own call every round's answers.
func rounds(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		r, ok := h.(Rounds)
		if !ok {
			skip(tb, "a plugin's own call gets the answers of every round so far", "Rounds")
		}

		for as, want := range map[Viewer]RoundsAnswer{Reader: {Read: true}, Writer: {Read: true, Write: true}} {
			out, ok := r.Handled(tb, as, json.RawMessage(`{}`))
			if !ok {
				tb.Errorf("for %s the call that asks in two rounds failed, want both rounds' answers in the last", as)

				continue
			}

			var got RoundsAnswer
			if err := json.Unmarshal(out, &got); err != nil || got != want {
				tb.Errorf("for %s the call answered %s, want %+v", as, out, want)
			}
		}
	}
}
