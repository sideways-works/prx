package prx

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// HostCall is one thing a page asks the host for: the same host calls an
// extension's routes make, such as reading its own records or what
// the host's API holds, each checked as the person viewing the page.
type HostCall struct {
	Call    string          `json:"call"`
	Meta    string          `json:"meta,omitempty"`
	Message string          `json:"message,omitempty"`
	ID      string          `json:"id,omitempty"`
	Body    json.RawMessage `json:"body,omitempty"`
	Repo    string          `json:"repo,omitempty"`
	Key     string          `json:"key,omitempty"`
	Prefix  string          `json:"prefix,omitempty"`
	Rev     *int64          `json:"rev,omitempty"`
	After   string          `json:"after,omitempty"`
	Limit   int             `json:"limit,omitempty"`
}

// HostAnswer is how one host call went: an error says why the host refused
// it, an answer what it gives back.
type HostAnswer struct {
	Call   string          `json:"call"`
	ID     string          `json:"id,omitempty"`
	Error  string          `json:"error,omitempty"`
	Answer json.RawMessage `json:"answer,omitempty"`
}

// Host makes a page's host calls. Ask answers a call's answer decoded
// into out (nil drops it), or a [*HostError] when the host refused it.
type Host interface {
	Ask(c HostCall, out any) error
}

// HostError is the host's refusal of a host call, with why.
type HostError struct {
	Call string
	Why  string
}

func (r *HostError) Error() string { return r.Call + ": " + r.Why }

// Ask makes a host call and answers its answer as T.
func Ask[T any](h Host, c HostCall) (T, error) {
	var out T

	err := h.Ask(c, &out)

	return out, err
}

// idOf is a call's own id, or one made of what it asks.
func idOf(c HostCall) string {
	if c.ID != "" {
		return c.ID
	}

	raw, _ := json.Marshal(c) //nolint:errcheck,errchkjson // strings, numbers and JSON
	sum := sha256.Sum256(raw)

	return "ui-" + hex.EncodeToString(sum[:8])
}

// answerInto reads a host call's answer into out.
func answerInto(c HostCall, a HostAnswer, out any) error {
	if a.Error != "" {
		return &HostError{Call: c.Call, Why: a.Error}
	}

	if out == nil || len(a.Answer) == 0 {
		return nil
	}

	if err := json.Unmarshal(a.Answer, out); err != nil {
		return fmt.Errorf("prx: %s's answer: %w", c.Call, err)
	}

	return nil
}
