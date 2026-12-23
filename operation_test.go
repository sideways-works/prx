package prx_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

var readTool = prx.ToolInfo{
	Name:        "page.read",
	Description: "Read a page of the wiki.",
	Input:       json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}},"required":["title"],"additionalProperties":false}`),
	Output:      json.RawMessage(`{"type":"object","properties":{"body":{"type":"string"}},"required":["body"]}`),
	Access:      "wiki:read",
	Place:       prx.PlaceRepo,
	Examples:    []prx.ToolExample{{Input: json.RawMessage(`{"title":"Home"}`), Output: json.RawMessage(`{"body":"Welcome"}`)}},
}

var writeTool = prx.ToolInfo{
	Name:        "page.write",
	Description: "Write a page of the wiki.",
	Input:       json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"},"body":{"type":"string"}},"required":["title","body"]}`),
	Access:      "wiki:write",
	Place:       prx.PlaceRepo,
	Writes:      true,
	Scopes:      []string{"contents:write"},
}

// A tool that checks: a reading one, a writing one with its scopes, and
// tools at places prx names no constant for.
func TestToolChecks(t *testing.T) {
	for _, place := range []string{prx.PlaceRepo, "pipeline", "team", "merge_request"} {
		tool := readTool
		tool.Place = place

		if err := tool.Check(); err != nil {
			t.Errorf("at a %s: %v", place, err)
		}
	}

	if err := writeTool.Check(); err != nil {
		t.Error(err)
	}
}

// A tool describe can't list is refused, saying why.
func TestToolCheckRefuses(t *testing.T) {
	change := map[string]func(*prx.ToolInfo){
		"an upper-case name":               func(t *prx.ToolInfo) { t.Name = "Page" },
		"a name over 64":                   func(t *prx.ToolInfo) { t.Name = strings.Repeat("a", 65) },
		"no description":                   func(t *prx.ToolInfo) { t.Description = " " },
		"a long description":               func(t *prx.ToolInfo) { t.Description = strings.Repeat("x", prx.MaxToolDescription+1) },
		"no access":                        func(t *prx.ToolInfo) { t.Access = "" },
		"an access not topic:action":       func(t *prx.ToolInfo) { t.Access = "read" },
		"no place":                         func(t *prx.ToolInfo) { t.Place = "" },
		"a place of another form":          func(t *prx.ToolInfo) { t.Place = "Repo/1" },
		"no input schema":                  func(t *prx.ToolInfo) { t.Input = nil },
		"an input schema of no type":       func(t *prx.ToolInfo) { t.Input = json.RawMessage(`{}`) },
		"an input schema of arrays":        func(t *prx.ToolInfo) { t.Input = json.RawMessage(`{"type":"array"}`) },
		"an input schema of two types":     func(t *prx.ToolInfo) { t.Input = json.RawMessage(`{"type":["object","null"]}`) },
		"an input schema that's true":      func(t *prx.ToolInfo) { t.Input = json.RawMessage(`true`) },
		"an input schema's remote $ref":    func(t *prx.ToolInfo) { t.Input = json.RawMessage(`{"type":"object","$ref":"http://169.254.169.254/"}`) },
		"an output schema of no type":      func(t *prx.ToolInfo) { t.Output = json.RawMessage(`{"properties":{}}`) },
		"a reading tool's scopes":          func(t *prx.ToolInfo) { t.Scopes = []string{"contents:write"} },
		"too many examples":                func(t *prx.ToolInfo) { t.Examples = make([]prx.ToolExample, prx.MaxToolExamples+1) },
		"an example's input that misfits":  func(t *prx.ToolInfo) { t.Examples = []prx.ToolExample{{Input: json.RawMessage(`{"title":1}`)}} },
		"an example's output that misfits": func(t *prx.ToolInfo) { t.Examples[0].Output = json.RawMessage(`{"text":"x"}`) },
		"an example over its bound": func(t *prx.ToolInfo) {
			t.Examples = []prx.ToolExample{{Input: json.RawMessage(`{"title":"` + strings.Repeat("x", prx.MaxToolExampleBytes) + `"}`)}}
		},
		"an example's output that isn't an object": func(t *prx.ToolInfo) {
			t.Output, t.Examples = nil, []prx.ToolExample{{Input: json.RawMessage(`{"title":"a"}`), Output: json.RawMessage(`"x"`)}}
		},
	}

	for name, f := range change {
		tool := readTool
		tool.Examples = append([]prx.ToolExample(nil), readTool.Examples...)
		f(&tool)

		if err := tool.Check(); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%s: %v", name, err)
		}
	}

	for name, scopes := range map[string][]string{
		"a scope of another form": {"Contents"},
		"a scope twice":           {"contents:write", "contents:write"},
	} {
		tool := writeTool
		tool.Scopes = scopes

		if err := tool.Check(); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A plugin's tools are at most MaxTools, of names its own, each full
// name at most MaxToolName characters.
func TestCheckTools(t *testing.T) {
	if err := prx.CheckTools("wiki", []prx.ToolInfo{readTool, writeTool}); err != nil {
		t.Fatal(err)
	}

	if err := prx.CheckTools("wiki", []prx.ToolInfo{readTool, readTool}); !errors.Is(err, prx.ErrTool) {
		t.Errorf("two of one name: %v", err)
	}

	if err := prx.CheckTools(strings.Repeat("w", prx.MaxToolName-len(readTool.Name)), []prx.ToolInfo{readTool}); !errors.Is(err, prx.ErrTool) {
		t.Errorf("a full name over its bound: %v", err)
	}

	many := make([]prx.ToolInfo, prx.MaxTools+1)
	for i := range many {
		many[i] = readTool
		many[i].Name = "t" + strings.Repeat("a", i)
	}

	if err := prx.CheckTools("w", many); !errors.Is(err, prx.ErrTool) {
		t.Errorf("too many tools: %v", err)
	}
}

// At install a host refuses an mcp of a protocol it doesn't know, a tool
// at a place it doesn't offer, an access the manifest doesn't declare, a
// scope its writes don't ask for.
func TestMCPCheck(t *testing.T) {
	host := prx.ToolHost{Places: []string{prx.PlaceRepo}, Permissions: []string{"wiki:read", "wiki:write"}, Scopes: []string{"contents:write"}}
	mcp := prx.MCP{Protocol: prx.OperationProtocol, Tools: []prx.ToolInfo{readTool, writeTool}}

	if err := mcp.Check("wiki", host); err != nil {
		t.Fatal(err)
	}

	for name, h := range map[string]prx.ToolHost{
		"no such place":      {Places: []string{prx.PlaceOrg}, Permissions: host.Permissions, Scopes: host.Scopes},
		"no such permission": {Places: host.Places, Permissions: []string{"wiki:read"}, Scopes: host.Scopes},
		"no such scope":      {Places: host.Places, Permissions: host.Permissions},
	} {
		if err := mcp.Check("wiki", h); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%s: %v", name, err)
		}
	}

	for _, protocol := range []int{0, prx.OperationProtocol + 1} {
		m := mcp
		m.Protocol = protocol

		if err := m.Check("wiki", host); !errors.Is(err, prx.ErrTool) {
			t.Errorf("protocol %d: %v", protocol, err)
		}
	}
}

// An answer is exactly one of an output, host calls and an error of a
// tool's code; an output is at most MaxOperationOutput.
func TestOperationAnswerCheck(t *testing.T) {
	out := json.RawMessage(`{"body":"x"}`)
	host := []prx.HostCall{{Call: "docs.list"}}
	refusal := &prx.OperationError{Code: prx.OperationConflict}

	for _, ok := range []prx.OperationAnswer{{Output: out}, {Host: host}, {Error: refusal}} {
		if err := ok.Check(); err != nil {
			t.Errorf("%+v: %v", ok, err)
		}
	}

	for name, bad := range map[string]prx.OperationAnswer{
		"empty":               {},
		"output and host":     {Output: out, Host: host},
		"output and error":    {Output: out, Error: refusal},
		"host and error":      {Host: host, Error: refusal},
		"an unknown code":     {Error: &prx.OperationError{Code: "forbidden"}},
		"an output too large": {Output: json.RawMessage(`"` + strings.Repeat("x", prx.MaxOperationOutput) + `"`)},
	} {
		if err := bad.Check(); !errors.Is(err, prx.ErrOperation) {
			t.Errorf("%s: %v", name, err)
		}
	}

	for code, want := range map[string]string{prx.OperationInvalid: prx.OperationInvalid, prx.OperationNotFound: prx.OperationNotFound, "gone": prx.OperationFailed, "": prx.OperationFailed} {
		if got := prx.OperationCodeOf(code); got != want {
			t.Errorf("%q reads as %q, want %q", code, got, want)
		}
	}
}

// An idempotency key is 1 to 255 characters of visible ASCII.
func TestCheckIdempotencyKey(t *testing.T) {
	for _, ok := range []string{"k", "0f8fad5b-d9cb-469f-a165-70867728950e", strings.Repeat("~", prx.MaxIdempotencyKey)} {
		if err := prx.CheckIdempotencyKey(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}

	for _, bad := range []string{"", "a b", "a\nb", "ä", strings.Repeat("k", prx.MaxIdempotencyKey+1)} {
		if err := prx.CheckIdempotencyKey(bad); !errors.Is(err, prx.ErrOperation) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// A tool's schemas check each call's input and output: the input at most
// MaxOperationInput, the output of a tool without an output schema any
// object.
func TestToolSchemas(t *testing.T) {
	s, err := writeTool.Schemas()
	if err != nil {
		t.Fatal(err)
	}

	if err := s.CheckInput(json.RawMessage(`{"title":"a","body":"b"}`)); err != nil {
		t.Error(err)
	}

	for _, in := range []string{`{"title":"a"}`, `{"title":"a","body":"` + strings.Repeat("x", prx.MaxOperationInput) + `"}`} {
		if err := s.CheckInput(json.RawMessage(in)); !errors.Is(err, prx.ErrFit) {
			t.Errorf("%.40s: %v", in, err)
		}
	}

	if err := s.CheckOutput(json.RawMessage(`{"any":1}`)); err != nil {
		t.Error(err)
	}

	for _, out := range []string{`[]`, `"x"`, `null`} {
		if err := s.CheckOutput(json.RawMessage(out)); !errors.Is(err, prx.ErrFit) {
			t.Errorf("%s: %v", out, err)
		}
	}
}

// A round finds the answer of an earlier round's host call by its name
// and id.
func TestOperationCallAnswer(t *testing.T) {
	c := prx.OperationCall{HostAnswers: []prx.HostAnswer{{Call: "a", ID: "1", Answer: json.RawMessage(`1`)}, {Call: "b", ID: "2", Error: "no"}}}

	if a, ok := c.Answer("b", "2"); !ok || a.Error != "no" {
		t.Errorf("%+v %v", a, ok)
	}

	if _, ok := c.Answer("b", "3"); ok {
		t.Error("an answer of no call")
	}

	if _, ok := c.Answer("a", "2"); ok {
		t.Error("an answer of another call of the id")
	}
}
