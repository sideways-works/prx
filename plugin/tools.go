package plugin

import (
	"encoding/json"
	"fmt"

	"github.com/sideways-works/prx"
)

// ToolFunc answers one call of a tool. A tool that needs the host first
// answers the host calls to make ([prx.OperationAnswer.Host]); it then
// runs again with their answers in the call's HostAnswers, those of every
// round so far ([prx.OperationCall.Answer] finds one by its call and id). A tool
// that writes gives each write host call an id of its own that a retry
// of the call asks again, with the same body, so the host makes it once
// for the call's idempotency key; another body under the id is refused.
type ToolFunc func(call prx.OperationCall) prx.OperationAnswer

type tool struct {
	info    prx.ToolInfo
	schemas prx.ToolSchemas
	run     ToolFunc
}

// Tool adds one of the plugin's tools: an operation its host offers in its
// API, and may offer as a command and an MCP tool. describe lists it
// under mcp.tools; the host checks the caller's access at the tool's place
// and its input against the schema before the plugin runs, and its output
// after.
//
// The runtime checks the call again before run sees it, and answers
// failed, the host's failure, for a call of another operation protocol, a
// place of another kind, a writing tool's call without an idempotency
// key, or input its schema refuses. It answers failed, too, for run's
// answer that breaks the contract ([prx.OperationAnswer.Check]), and
// reads an error code no tool answers with as failed.
func Tool(info prx.ToolInfo, run ToolFunc) Option {
	return Option(func(c *config) error {
		if err := info.Check(); err != nil {
			return fmt.Errorf("plugin: %w", err)
		}

		if run == nil {
			return fmt.Errorf("plugin: %w %q: it has no function", prx.ErrTool, info.Name)
		}

		for _, t := range c.tools {
			if t.info.Name == info.Name {
				return fmt.Errorf("plugin: %w %q: two tools have one name", prx.ErrTool, info.Name)
			}
		}

		if len(c.tools) == prx.MaxTools {
			return fmt.Errorf("plugin: %w: at most %d tools", prx.ErrTool, prx.MaxTools)
		}

		schemas, err := info.Schemas()
		if err != nil {
			return fmt.Errorf("plugin: %w", err)
		}

		c.tools = append(c.tools, tool{info: info, schemas: schemas, run: run})

		return nil
	})
}

// operation answers the operation call: the tool it names runs, and an
// unknown one is not found.
func (c *config) operation(in []byte) ([]byte, error) {
	var call prx.OperationCall
	if err := json.Unmarshal(in, &call); err != nil {
		return nil, fmt.Errorf("plugin: the operation call: %w", err)
	}

	out, err := json.Marshal(c.answer(call))
	if err != nil {
		return nil, fmt.Errorf("plugin: the answer of %s: %w", call.Tool, err)
	}

	return out, nil
}

func (c *config) answer(call prx.OperationCall) prx.OperationAnswer {
	if call.Protocol != prx.OperationProtocol {
		return failed("the host sent operation protocol %d, this plugin speaks %d", call.Protocol, prx.OperationProtocol)
	}

	var t *tool

	for i := range c.tools {
		if c.tools[i].info.Name == call.Tool {
			t = &c.tools[i]

			break
		}
	}

	if t == nil {
		return prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationNotFound, Message: "no tool " + call.Tool}}
	}

	if err := t.refuses(call); err != nil {
		return failed("the host's call of %s: %v", call.Tool, err)
	}

	a := t.run(call)

	if a.Error != nil && prx.OperationCodeOf(a.Error.Code) != a.Error.Code {
		a.Error = &prx.OperationError{Code: prx.OperationFailed, Message: fmt.Sprintf("the tool answered the code %q: %s", a.Error.Code, a.Error.Message)}
	}

	if err := a.Check(); err != nil {
		return failed("the answer of %s: %v", call.Tool, err)
	}

	return a
}

// refuses says why the host shouldn't have made the call, or nil: the
// host checks each of these before the plugin runs.
func (t *tool) refuses(call prx.OperationCall) error {
	if call.Place.Kind != t.info.Place {
		return fmt.Errorf("%w: a place of kind %q, the tool runs at a %s", prx.ErrOperation, call.Place.Kind, t.info.Place)
	}

	if t.info.Writes {
		if err := prx.CheckIdempotencyKey(call.IdempotencyKey); err != nil {
			return fmt.Errorf("a writing tool's call: %w", err)
		}
	}

	if err := t.schemas.CheckInput(call.Input); err != nil {
		return fmt.Errorf("input its schema refuses: %w", err)
	}

	return nil
}

func failed(why string, args ...any) prx.OperationAnswer {
	return prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationFailed, Message: fmt.Sprintf(why, args...)}}
}

// toolInfos are the tools as describe lists them.
func (c *config) toolInfos() []prx.ToolInfo {
	out := make([]prx.ToolInfo, 0, len(c.tools))
	for _, t := range c.tools {
		out = append(out, t.info)
	}

	return out
}
