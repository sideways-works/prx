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
	WriteTool = prx.ToolInfo{
		Name:        "record.write",
		Description: "Write the note given to the plugin's own record.",
		Input:       json.RawMessage(`{"type":"object","properties":{"note":{"type":"string","maxLength":200},"write":{"type":"object"}},"required":["note","write"],"additionalProperties":false}`),
		Output:      json.RawMessage(`{"type":"object","properties":{"note":{"type":"string"},"place":{"type":"string"},"wrote":{"type":"boolean"}},"required":["note","place","wrote"],"additionalProperties":false}`),
		Access:      Write,
		Place:       prx.PlaceInstance,
		Writes:      true,
	}
)

// ToolInput is the input of the reference plugin's tools: Q is the
// reading tool's words and Note the writing tool's; Write, a host call
// that writes ([Operations.Write]), is the write the tool makes; and
// BadOutput asks the reading tool for an output its schema refuses.
type ToolInput struct {
	Q         string        `json:"q,omitempty"`
	Note      string        `json:"note,omitempty"`
	Write     *prx.HostCall `json:"write,omitempty"`
	BadOutput bool          `json:"bad_output,omitempty"`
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

	if _, ok := call.Answer(holdsID); !ok {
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
	a, ok := call.Answer(writeID)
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
