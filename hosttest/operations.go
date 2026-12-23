package hosttest

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

// Operations is a host that offers a plugin's tools (hosting's
// "Operations"), the reference plugin's [ReadTool] and [WriteTool] among
// them, at [prx.PlaceInstance].
type Operations interface {
	// Operate calls one of the reference plugin's tools, named as the
	// plugin names it (the host offers it as <plugin>.<tool>), for as,
	// through the host's own API as a client calls a tool, at the
	// instance, with input, and with key as the idempotency key unless it
	// is empty. It answers the tool's output, or the code of the refusal.
	Operate(tb testing.TB, tool string, as Viewer, input json.RawMessage, key string) Operated
	// Write is a host call that writes one of the reference plugin's own
	// records, which the host makes for a writing tool each time one asks:
	// the reference plugin's tools make it as their input asks
	// ([ToolInput]).
	Write(tb testing.TB) prx.HostCall
	// Writes counts the writes the host made through Write so far: a
	// write it answered again under an idempotency key, without writing,
	// counts once.
	Writes(tb testing.TB) int
	// Calls counts the operation calls the host started on the reference
	// plugin so far, a call's rounds counting once.
	Calls(tb testing.TB) int
}

// Operated is how the host answered a call of a tool: the tool's output,
// or the code of the refusal, the host's or the tool's:
// [prx.OperationForbidden] or one of [prx.OperationCodes].
type Operated struct {
	Output json.RawMessage
	Code   string
}

// operations checks a host's tools, when it offers them.
func operations(h Host) func(*testing.T) {
	return func(t *testing.T) {
		ops, ok := h.(Operations)
		if !ok {
			skip(t, "a host that offers tools checks their access, input, output and keys", "Operations")
		}

		t.Run("a tool runs at the place the host resolved", func(t *testing.T) { opsRun(ops)(t) })
		t.Run("a tool's access is checked before it runs", func(t *testing.T) { opsAccess(ops)(t) })
		t.Run("input its schema refuses is refused without a call", func(t *testing.T) { opsInput(ops)(t) })
		t.Run("an output its schema refuses is failed", func(t *testing.T) { opsOutput(ops)(t) })
		t.Run("a tool the plugin doesn't have is not found", func(t *testing.T) { opsNotFound(ops)(t) })
		t.Run("a writing tool needs an idempotency key", func(t *testing.T) { opsKey(ops)(t) })
		t.Run("one key runs a writing tool once", func(t *testing.T) { opsOnce(ops)(t) })
		t.Run("a reading tool's write is refused", func(t *testing.T) { opsReadOnly(ops)(t) })
		t.Run("a call that ends after its write runs again under its key, writing once", func(t *testing.T) { opsCrash(ops)(t) })
	}
}

// key is an idempotency key of its own.
func key(tb testing.TB) string {
	tb.Helper()

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		tb.Fatal(err)
	}

	return "prx-conformance-" + hex.EncodeToString(b)
}

func input(tb testing.TB, in ToolInput) json.RawMessage {
	tb.Helper()

	raw, err := json.Marshal(in)
	if err != nil {
		tb.Fatal(err)
	}

	return raw
}

func outputOf(tb testing.TB, o Operated) ToolOutput {
	tb.Helper()

	if o.Code != "" || o.Output == nil {
		tb.Fatalf("the host refused the call as %q, want the tool's output", o.Code)
	}

	var out ToolOutput
	if err := json.Unmarshal(o.Output, &out); err != nil {
		tb.Fatalf("the output %s: %v", o.Output, err)
	}

	return out
}

// counts are a host's writes and calls at one moment.
type counts struct{ writes, calls int }

func counted(tb testing.TB, ops Operations) counts {
	tb.Helper()

	return counts{writes: ops.Writes(tb), calls: ops.Calls(tb)}
}

// refusedAs checks the host refused the call as code, without calling the
// plugin and without a write.
func refusedAs(tb testing.TB, ops Operations, what string, o Operated, code string, before counts) {
	tb.Helper()

	if o.Code != code || o.Output != nil {
		tb.Errorf("%s: answered %q %s, want refused as %q", what, o.Code, o.Output, code)
	}

	now := counted(tb, ops)
	if now.calls != before.calls {
		tb.Errorf("%s: the host called the plugin, want it refused without a call", what)
	}

	if now.writes != before.writes {
		tb.Errorf("%s: the host made %d writes, want none", what, now.writes-before.writes)
	}
}

func opsRun(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		out := outputOf(tb, ops.Operate(tb, ReadTool.Name, Reader, input(tb, ToolInput{Q: "hello"}), ""))
		if out.Q != "hello" || out.Place != prx.PlaceInstance || out.Wrote != nil {
			tb.Errorf("the reading tool answered %+v, want hello at %s", out, prx.PlaceInstance)
		}
	}
}

func opsAccess(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		before := counted(tb, ops)
		o := ops.Operate(tb, WriteTool.Name, Reader, input(tb, ToolInput{Note: "n", Write: new(ops.Write(tb))}), key(tb))
		refusedAs(tb, ops, "the writing tool for a reader without its access", o, prx.OperationForbidden, before)
	}
}

func opsInput(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		write, err := json.Marshal(ops.Write(tb))
		if err != nil {
			tb.Fatal(err)
		}

		before := counted(tb, ops)

		for name, in := range map[string]string{
			"a note that isn't a string": `{"note":5,"write":` + string(write) + `}`,
			"a property it doesn't take": `{"note":"n","write":` + string(write) + `,"extra":1}`,
			"no note":                    `{"write":` + string(write) + `}`,
			"a note too long":            `{"note":"` + strings.Repeat("n", 201) + `","write":` + string(write) + `}`,
			"input over its bound":       `{"note":"n","write":` + string(write) + `,"pad":"` + strings.Repeat("x", prx.MaxOperationInput) + `"}`,
			"input that's no object":     `["n"]`,
		} {
			o := ops.Operate(tb, WriteTool.Name, Writer, json.RawMessage(in), key(tb))
			refusedAs(tb, ops, name, o, prx.OperationInvalid, before)
		}
	}
}

func opsOutput(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		o := ops.Operate(tb, ReadTool.Name, Reader, input(tb, ToolInput{Q: "x", BadOutput: true}), "")
		if o.Code != prx.OperationFailed || o.Output != nil {
			tb.Errorf("an output the schema refuses: answered %q %s, want %q", o.Code, o.Output, prx.OperationFailed)
		}
	}
}

func opsNotFound(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		o := ops.Operate(tb, "record.none", Writer, input(tb, ToolInput{Q: "x"}), key(tb))
		if o.Code != prx.OperationNotFound {
			tb.Errorf("a tool the plugin doesn't have: answered %q %s, want %q", o.Code, o.Output, prx.OperationNotFound)
		}
	}
}

func opsKey(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		in := input(tb, ToolInput{Note: "n", Write: new(ops.Write(tb))})
		before := counted(tb, ops)

		for name, k := range map[string]string{
			"no key":               "",
			"a key with a space":   "a b",
			"a key over its bound": strings.Repeat("k", prx.MaxIdempotencyKey+1),
		} {
			refusedAs(tb, ops, name, ops.Operate(tb, WriteTool.Name, Writer, in, k), prx.OperationInvalid, before)
		}
	}
}

func opsOnce(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		in := input(tb, ToolInput{Note: "once", Write: new(ops.Write(tb))})
		k := key(tb)
		before := ops.Writes(tb)

		first := ops.Operate(tb, WriteTool.Name, Writer, in, k)
		if out := outputOf(tb, first); out.Note != "once" || out.Wrote == nil || !*out.Wrote {
			tb.Fatalf("the writing tool answered %+v, want its write made", out)
		}

		if n := ops.Writes(tb); n != before+1 {
			tb.Fatalf("the host made %d writes, want 1", n-before)
		}

		again := ops.Operate(tb, WriteTool.Name, Writer, in, k)
		if again.Code != "" || !bytes.Equal(again.Output, first.Output) {
			tb.Errorf("the same key and input again: %q %s, want the first answer %s", again.Code, again.Output, first.Output)
		}

		other := ops.Operate(tb, WriteTool.Name, Writer, input(tb, ToolInput{Note: "other", Write: new(ops.Write(tb))}), k)
		if other.Code != prx.OperationConflict {
			tb.Errorf("the same key with another input: %q %s, want %q", other.Code, other.Output, prx.OperationConflict)
		}

		if n := ops.Writes(tb); n != before+1 {
			tb.Errorf("one key made %d writes, want 1", n-before)
		}

		outputOf(tb, ops.Operate(tb, WriteTool.Name, Writer, in, key(tb)))

		if n := ops.Writes(tb); n != before+2 {
			tb.Errorf("another key made %d writes, want 1", n-before-1)
		}
	}
}

func opsReadOnly(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		before := ops.Writes(tb)

		out := outputOf(tb, ops.Operate(tb, ReadTool.Name, Writer, input(tb, ToolInput{Q: "x", Write: new(ops.Write(tb))}), ""))
		if out.Wrote == nil || *out.Wrote {
			tb.Errorf("the reading tool's write: %+v, want refused", out)
		}

		if n := ops.Writes(tb); n != before {
			tb.Errorf("the reading tool made %d writes, want none", n-before)
		}
	}
}

func opsCrash(ops Operations) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		in := input(tb, ToolInput{Note: "crash", Write: new(ops.Write(tb)), CrashAfterWrite: true})
		k := key(tb)
		before := counted(tb, ops)

		for i := range 2 {
			if o := ops.Operate(tb, WriteTool.Name, Writer, in, k); o.Code != prx.OperationFailed || o.Output != nil {
				tb.Errorf("run %d of a tool that crashes after its write: answered %q %s, want %q", i+1, o.Code, o.Output, prx.OperationFailed)
			}
		}

		now := counted(tb, ops)
		if now.calls != before.calls+2 {
			tb.Errorf("the key of a call that ended without an answer: %d calls under it, want 2, the key free again", now.calls-before.calls)
		}

		if now.writes != before.writes+1 {
			tb.Errorf("the same write under one key, asked by two runs: %d writes, want 1", now.writes-before.writes)
		}
	}
}
