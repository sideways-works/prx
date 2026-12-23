package hosttest

import (
	"encoding/json"
	"fmt"

	"github.com/sideways-works/prx"
)

// The reference plugin's tools, which a host that offers operations
// offers as <plugin>.<tool> at [prx.PlaceInstance]. Neither names a write
// scope: the writing tool writes the plugin's own records alone.
var (
	// ReadTool reads: it asks the host whether the caller holds [Read]
	// (page.require), then answers the words it was given and the place
	// it ran at. Asked to, it tries a write in a round of its own after
	// that (see [ToolInput]), which the host refuses, and says whether the
	// write went through, so it needs both rounds' answers; or it answers
	// an output its schema refuses.
	ReadTool = prx.ToolInfo{
		Name:        "record.read",
		Description: "Answer the words given and the place the tool ran at.",
		Input:       json.RawMessage(`{"type":"object","properties":{"q":{"type":"string","maxLength":200},"write":{"type":"object"},"bad_output":{"type":"boolean"}},"required":["q"],"additionalProperties":false}`),
		Output:      json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"},"place":{"type":"string"},"wrote":{"type":"boolean"}},"required":["q","place"],"additionalProperties":false}`),
		Access:      Read,
		Place:       prx.PlaceInstance,
		Examples:    []prx.ToolExample{{Input: json.RawMessage(`{"q":"hello"}`), Output: json.RawMessage(`{"q":"hello","place":"instance"}`)}},
	}
	// WriteTool writes: it makes the write its input names, once, and
	// answers its note, the place and whether the write went through.
	// Asked to, it crashes once its write is answered, so the call ends
	// without an answer.
	WriteTool = prx.ToolInfo{
		Name:        "record.write",
		Description: "Write the note given to the plugin's own record.",
		Input:       json.RawMessage(`{"type":"object","properties":{"note":{"type":"string","maxLength":200},"write":{"type":"object"},"crash_after_write":{"type":"boolean"}},"required":["note","write"],"additionalProperties":false}`),
		Output:      json.RawMessage(`{"type":"object","properties":{"note":{"type":"string"},"place":{"type":"string"},"wrote":{"type":"boolean"}},"required":["note","place","wrote"],"additionalProperties":false}`),
		Access:      Write,
		Place:       prx.PlaceInstance,
		Writes:      true,
	}
)

// ToolInput is the input of the reference plugin's tools: Q is the
// reading tool's words and Note the writing tool's; Write, a host call
// that writes ([Operations.Write]), is the write the tool makes; and
// BadOutput asks the reading tool for an output its schema refuses;
// CrashAfterWrite asks the writing tool to crash once its write is
// answered.
type ToolInput struct {
	Q               string        `json:"q,omitempty"`
	Note            string        `json:"note,omitempty"`
	Write           *prx.HostCall `json:"write,omitempty"`
	BadOutput       bool          `json:"bad_output,omitempty"`
	CrashAfterWrite bool          `json:"crash_after_write,omitempty"`
}

// ToolOutput is the output of the reference plugin's tools: the words or
// the note given, the kind of place the tool ran at, and whether the
// write it made went through.
type ToolOutput struct {
	Q     string `json:"q,omitempty"`
	Note  string `json:"note,omitempty"`
	Place string `json:"place"`
	Wrote *bool  `json:"wrote,omitempty"`
}

// writeID is the id of the tools' write host call, the same in a retry;
// holdsID the reading tool's page.require.
const (
	writeID = "record.write"
	holdsID = "record.holds"
)

func readRecord(call prx.OperationCall) prx.OperationAnswer {
	in, a, done := toolInput(call)
	if done {
		return a
	}

	if in.BadOutput {
		return prx.OperationAnswer{Output: json.RawMessage(`{"q":1,"place":"nowhere","extra":true}`)}
	}

	if _, ok := call.Answer(prx.HostRequire, holdsID); !ok {
		return prx.OperationAnswer{Host: []prx.HostCall{{Call: prx.HostRequire, ID: holdsID, Key: Read}}}
	}

	out := ToolOutput{Q: in.Q, Place: call.Place.Kind}
	if in.Write != nil {
		wrote, ask := wrote(call, *in.Write)
		if ask != nil {
			return *ask
		}

		out.Wrote = &wrote
	}

	return output(out)
}

func writeRecord(call prx.OperationCall) prx.OperationAnswer {
	in, a, done := toolInput(call)
	if done {
		return a
	}

	written, ask := wrote(call, *in.Write)
	if ask != nil {
		return *ask
	}

	if in.CrashAfterWrite {
		panic("hosttest: the writing tool crashes after its write, as asked")
	}

	return output(ToolOutput{Note: in.Note, Place: call.Place.Kind, Wrote: &written})
}

// toolInput reads the call's input, or answers failed: the runtime
// checked it against the schema already.
func toolInput(call prx.OperationCall) (ToolInput, prx.OperationAnswer, bool) {
	var in ToolInput
	if err := json.Unmarshal(call.Input, &in); err != nil {
		return in, failed(err), true
	}

	return in, prx.OperationAnswer{}, false
}

// wrote says whether the host made the write, or asks for it first.
func wrote(call prx.OperationCall, write prx.HostCall) (bool, *prx.OperationAnswer) {
	a, ok := call.Answer(write.Call, writeID)
	if !ok {
		write.ID = writeID

		return false, &prx.OperationAnswer{Host: []prx.HostCall{write}}
	}

	return a.Error == "", nil
}

func output(out ToolOutput) prx.OperationAnswer {
	raw, err := json.Marshal(out)
	if err != nil {
		return failed(err)
	}

	return prx.OperationAnswer{Output: raw}
}

func failed(err error) prx.OperationAnswer {
	return prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationFailed, Message: fmt.Sprintf("hosttest: %v", err)}}
}

// CallRounds is the reference plugin's own call ([plugin.Handle]) that a
// host runs as it runs a route's or a receive's: it asks whether the
// caller holds [Read], then in a round of its own whether they hold
// [Write], and answers both ([RoundsAnswer]). It needs both rounds'
// answers in the last.
const CallRounds = "conformance.rounds"

// RoundsAnswer is CallRounds's answer: what the host answered it asked.
type RoundsAnswer struct {
	Read  bool `json:"read"`
	Write bool `json:"write"`
}

// The ids of CallRounds's host calls.
const (
	roundsRead  = "rounds.read"
	roundsWrite = "rounds.write"
)

func roundsCall(_ string, in []byte) ([]byte, error) {
	var req struct {
		HostAnswers []prx.HostAnswer `json:"host_answers"`
	}
	if err := json.Unmarshal(in, &req); err != nil {
		return nil, fmt.Errorf("hosttest: the request: %w", err)
	}

	// the answers read as an operation's are
	asked := prx.OperationCall{HostAnswers: req.HostAnswers}

	read, ok := asked.Answer(prx.HostRequire, roundsRead)
	if !ok {
		return json.Marshal(prx.OperationAnswer{Host: []prx.HostCall{{Call: prx.HostRequire, ID: roundsRead, Key: Read}}}) //nolint:wrapcheck // a struct's
	}

	write, ok := asked.Answer(prx.HostRequire, roundsWrite)
	if !ok {
		return json.Marshal(prx.OperationAnswer{Host: []prx.HostCall{{Call: prx.HostRequire, ID: roundsWrite, Key: Write}}}) //nolint:wrapcheck // a struct's
	}

	var out RoundsAnswer

	if err := json.Unmarshal(read.Answer, &out.Read); err != nil {
		return nil, fmt.Errorf("hosttest: page.require's answer: %w", err)
	}

	if err := json.Unmarshal(write.Answer, &out.Write); err != nil {
		return nil, fmt.Errorf("hosttest: page.require's answer: %w", err)
	}

	return json.Marshal(out) //nolint:wrapcheck // a struct's
}
