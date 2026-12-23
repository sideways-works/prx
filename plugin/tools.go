package plugin

import (
	"encoding/json"
	"fmt"

	"github.com/sideways-works/prx"
)

// ToolFunc answers one call of a tool. A tool that needs the host first
// answers the host calls to make ([prx.OperationAnswer.Host]); it then
// runs again with their answers in the call's HostAnswers.
type ToolFunc func(call prx.OperationCall) prx.OperationAnswer

type tool struct {
	info prx.ToolInfo
	run  ToolFunc
}

// Tool adds one of the plugin's tools: an operation its host offers in its
// API, and as a command and an MCP tool. describe lists it under
// mcp.tools; the host checks the caller's access at the tool's place and
// its input against the schema before the plugin runs, and its output
// after.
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

		c.tools = append(c.tools, tool{info: info, run: run})

		if c.calls == nil {
			c.calls = map[string]prx.CallHandler{}
		}

		c.calls[prx.CallOperation] = c.operation

		return nil
	})
}

// operation answers the operation call: the tool it names runs, and an
// unknown one is not found.
func (c *config) operation(_ string, in []byte) ([]byte, error) {
	var call prx.OperationCall
	if err := json.Unmarshal(in, &call); err != nil {
		return nil, fmt.Errorf("plugin: the operation call: %w", err)
	}

	answer := prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationNotFound, Message: "no tool " + call.Tool}}

	for _, t := range c.tools {
		if t.info.Name == call.Tool {
			answer = t.run(call)

			break
		}
	}

	out, err := json.Marshal(answer)
	if err != nil {
		return nil, fmt.Errorf("plugin: the answer of %s: %w", call.Tool, err)
	}

	return out, nil
}

// toolInfos are the tools as describe lists them.
func (c *config) toolInfos() []prx.ToolInfo {
	out := make([]prx.ToolInfo, 0, len(c.tools))
	for _, t := range c.tools {
		out = append(out, t.info)
	}

	return out
}
