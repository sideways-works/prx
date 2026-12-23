//go:build !(js && wasm)

package prx

import (
	"encoding/json"
	"testing"
)

// A round's answers follow the kept ones; one of a kept call's name and
// id takes its place, and answers without an id are each kept.
func TestWithAnswersAddsToTheRoundsBefore(t *testing.T) {
	in := []byte(`{"tool":"t","host_answers":[{"call":"c","id":"a","answer":1},{"call":"c","answer":2}]}`)

	out, err := withAnswers(in, json.RawMessage(`[{"call":"c","id":"a","answer":3},{"call":"c","answer":4},{"call":"c","answer":5}]`))
	if err != nil {
		t.Fatal(err)
	}

	want := `{"host_answers":[{"call":"c","id":"a","answer":3},{"call":"c","answer":2},{"call":"c","answer":4},{"call":"c","answer":5}],"tool":"t"}`
	if string(out) != want {
		t.Errorf("%s, want %s", out, want)
	}

	if _, err := withAnswers([]byte(`{"host_answers":{}}`), json.RawMessage(`[]`)); err == nil {
		t.Error("host_answers that aren't a list were taken")
	}
}
