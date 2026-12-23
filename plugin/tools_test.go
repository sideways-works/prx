package plugin_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

var search = prx.ToolInfo{
	Name:        "page.search",
	Description: "Search the wiki's pages.",
	Input:       json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`),
	Output:      json.RawMessage(`{"type":"object"}`),
	Access:      "wiki:read",
	Place:       prx.PlaceRepo,
}

var save = prx.ToolInfo{
	Name:        "page.save",
	Description: "Save a page of the wiki.",
	Input:       json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}`),
	Access:      "wiki:write",
	Place:       prx.PlaceRepo,
	Writes:      true,
}

func refused(code, why string) prx.OperationAnswer {
	return prx.OperationAnswer{Error: &prx.OperationError{Code: code, Message: why}}
}

// searchTool asks the host for the pages, then for their owners, then
// answers the pages whose title holds the words with their owners: each
// round sees the answers of the rounds before.
func searchTool(call prx.OperationCall) prx.OperationAnswer {
	pages, ok := call.Answer("docs.list", "pages")
	if !ok {
		return prx.OperationAnswer{Host: []prx.HostCall{{Call: "docs.list", ID: "pages"}}}
	}

	owners, ok := call.Answer("docs.owners", "owners")
	if !ok {
		return prx.OperationAnswer{Host: []prx.HostCall{{Call: "docs.owners", ID: "owners"}}}
	}

	var titles []string
	if err := json.Unmarshal(pages.Answer, &titles); err != nil {
		return refused(prx.OperationFailed, err.Error())
	}

	var by map[string]string
	if err := json.Unmarshal(owners.Answer, &by); err != nil {
		return refused(prx.OperationFailed, err.Error())
	}

	var in struct {
		Q string `json:"q"`
	}

	if err := json.Unmarshal(call.Input, &in); err != nil {
		return refused(prx.OperationInvalid, err.Error())
	}

	found := map[string]string{}

	for _, t := range titles {
		if strings.Contains(t, in.Q) {
			found[t] = by[t]
		}
	}

	out, err := json.Marshal(struct {
		By    string            `json:"by"`
		Pages map[string]string `json:"pages"`
		Place string            `json:"place"`
	}{call.Caller.Subject, found, call.Place.ID})
	if err != nil {
		return refused(prx.OperationFailed, err.Error())
	}

	return prx.OperationAnswer{Output: out}
}

func saved(call prx.OperationCall) prx.OperationAnswer {
	return prx.OperationAnswer{Output: json.RawMessage(`{"key":"` + call.IdempotencyKey + `"}`)}
}

// run makes one call of the plugin as its host would, on the command line.
func run(t *testing.T, p *plugin.Plugin, call string, in any) []byte {
	t.Helper()

	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if code := p.Main([]string{call}, bytes.NewReader(body), &out); code != 0 {
		t.Fatalf("%s exited %d", call, code)
	}

	return out.Bytes()
}

func operate(t *testing.T, p *plugin.Plugin, call prx.OperationCall) prx.OperationAnswer {
	t.Helper()

	var a prx.OperationAnswer
	if err := json.Unmarshal(run(t, p, prx.CallOperation, call), &a); err != nil {
		t.Fatal(err)
	}

	return a
}

var atRepo = prx.Place{Kind: prx.PlaceRepo, ID: "r1", Props: map[string]string{"repo": "acme/api"}}

// A plugin's tools are listed under mcp in describe, with the operation
// protocol, and the operation call runs the one it names, in rounds of
// host calls, each round with the answers of every round before.
func TestATool(t *testing.T) {
	p, err := plugin.New(empty, plugin.Describe(map[string]any{"name": "wiki", "kind": "operation"}), plugin.Tool(search, searchTool))
	if err != nil {
		t.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		t.Fatal(err)
	}

	var d struct {
		Kind string  `json:"kind"`
		MCP  prx.MCP `json:"mcp"`
	}
	if err := json.Unmarshal(raw, &d); err != nil || d.MCP.Protocol != prx.OperationProtocol || len(d.MCP.Tools) != 1 || d.MCP.Tools[0].Name != "page.search" || d.MCP.Tools[0].Access != "wiki:read" {
		t.Fatalf("%v: %s", err, raw)
	}

	call := prx.OperationCall{
		Protocol: prx.OperationProtocol, Tool: "page.search", Input: json.RawMessage(`{"q":"Release"}`),
		Place: atRepo, Caller: prx.Caller{Subject: "mara", Role: "developer"},
	}

	if first := operate(t, p, call); len(first.Host) != 1 || first.Host[0].ID != "pages" {
		t.Fatalf("%+v", first)
	}

	call.HostAnswers = []prx.HostAnswer{{Call: "docs.list", ID: "pages", Answer: json.RawMessage(`["Release notes","Onboarding","Release train"]`)}}

	if second := operate(t, p, call); len(second.Host) != 1 || second.Host[0].ID != "owners" {
		t.Fatalf("%+v", second)
	}

	call.HostAnswers = append(call.HostAnswers, prx.HostAnswer{Call: "docs.owners", ID: "owners", Answer: json.RawMessage(`{"Release notes":"lena","Release train":"omar"}`)})

	if third := operate(t, p, call); string(third.Output) != `{"by":"mara","pages":{"Release notes":"lena","Release train":"omar"},"place":"r1"}` {
		t.Errorf("%+v", third)
	}

	call.Tool = "page.delete"

	if missing := operate(t, p, call); missing.Error == nil || missing.Error.Code != prx.OperationNotFound {
		t.Errorf("%+v", missing)
	}
}

// The kit runs a tool's rounds as a host does, every round's answers kept.
func TestKitOperates(t *testing.T) {
	host := plugin.HostFunc(func(c prx.HostCall) prx.HostAnswer {
		switch c.Call {
		case "docs.list":
			return prx.HostAnswer{Answer: json.RawMessage(`["Release notes","Onboarding"]`)}
		case "docs.owners":
			return prx.HostAnswer{Answer: json.RawMessage(`{"Release notes":"lena"}`)}
		}

		return prx.HostAnswer{Error: "no such call"}
	})

	k, err := plugin.NewKit(empty, host, nil, plugin.Tool(search, searchTool))
	if err != nil {
		t.Fatal(err)
	}

	a, err := k.Operate(prx.OperationCall{Tool: "page.search", Input: json.RawMessage(`{"q":"notes"}`), Place: atRepo, Caller: prx.Caller{Subject: "mara"}})
	if err != nil || string(a.Output) != `{"by":"mara","pages":{"Release notes":"lena"},"place":"r1"}` {
		t.Errorf("%v: %+v", err, a)
	}

	forever, err := plugin.NewKit(empty, host, nil, plugin.Tool(search, func(prx.OperationCall) prx.OperationAnswer {
		return prx.OperationAnswer{Host: []prx.HostCall{{Call: "docs.list"}}}
	}))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := forever.Operate(prx.OperationCall{Tool: "page.search", Input: json.RawMessage(`{"q":"x"}`), Place: atRepo}); err == nil {
		t.Error("a tool that asks for ever answered")
	}
}

// The runtime answers failed, before the tool runs, for a call the host
// should have refused: another operation protocol, a place of another
// kind, a writing tool's call without an idempotency key, input its schema
// refuses.
func TestToolRefusesWhatTheHostShouldHave(t *testing.T) {
	ran := 0
	counted := func(call prx.OperationCall) prx.OperationAnswer { ran++; return saved(call) }

	p, err := plugin.New(empty, plugin.Tool(save, counted))
	if err != nil {
		t.Fatal(err)
	}

	good := prx.OperationCall{Protocol: prx.OperationProtocol, Tool: "page.save", Input: json.RawMessage(`{"title":"Home"}`), Place: atRepo, IdempotencyKey: "k1"}

	if a := operate(t, p, good); string(a.Output) != `{"key":"k1"}` {
		t.Fatalf("%+v", a)
	}

	for name, change := range map[string]func(*prx.OperationCall){
		"no protocol":        func(c *prx.OperationCall) { c.Protocol = 0 },
		"a newer protocol":   func(c *prx.OperationCall) { c.Protocol = prx.OperationProtocol + 1 },
		"an org":             func(c *prx.OperationCall) { c.Place.Kind = prx.PlaceOrg },
		"no place":           func(c *prx.OperationCall) { c.Place = prx.Place{} },
		"no key":             func(c *prx.OperationCall) { c.IdempotencyKey = "" },
		"a key with a space": func(c *prx.OperationCall) { c.IdempotencyKey = "k 1" },
		"input it refuses":   func(c *prx.OperationCall) { c.Input = json.RawMessage(`{"title":1}`) },
		"no input":           func(c *prx.OperationCall) { c.Input = nil },
		"input too large": func(c *prx.OperationCall) {
			c.Input = json.RawMessage(`{"title":"` + strings.Repeat("x", prx.MaxOperationInput) + `"}`)
		},
	} {
		call := good
		change(&call)

		if a := operate(t, p, call); a.Error == nil || a.Error.Code != prx.OperationFailed || a.Output != nil {
			t.Errorf("%s: %+v", name, a)
		}
	}

	if ran != 1 {
		t.Errorf("the tool ran %d times, want once", ran)
	}
}

// A tool's answer that breaks the contract reaches the host as failed,
// and an error code no tool answers with reads as failed.
func TestToolAnswersBreakingTheContractFail(t *testing.T) {
	for name, answer := range map[string]prx.OperationAnswer{
		"empty":            {},
		"output and host":  {Output: json.RawMessage(`{}`), Host: []prx.HostCall{{Call: "docs.list"}}},
		"output and error": {Output: json.RawMessage(`{}`), Error: &prx.OperationError{Code: prx.OperationConflict}},
		"an unknown code":  refused("forbidden", "no"),
		"an empty code":    refused("", "no"),
	} {
		p, err := plugin.New(empty, plugin.Tool(search, func(prx.OperationCall) prx.OperationAnswer { return answer }))
		if err != nil {
			t.Fatal(err)
		}

		a := operate(t, p, prx.OperationCall{Protocol: prx.OperationProtocol, Tool: "page.search", Input: json.RawMessage(`{"q":"x"}`), Place: atRepo})
		if a.Error == nil || a.Error.Code != prx.OperationFailed || a.Output != nil || a.Host != nil {
			t.Errorf("%s: %+v", name, a)
		}
	}

	p, err := plugin.New(empty, plugin.Tool(search, func(prx.OperationCall) prx.OperationAnswer { return refused(prx.OperationConflict, "stale") }))
	if err != nil {
		t.Fatal(err)
	}

	if a := operate(t, p, prx.OperationCall{Protocol: prx.OperationProtocol, Tool: "page.search", Input: json.RawMessage(`{"q":"x"}`), Place: atRepo}); a.Error == nil || a.Error.Code != prx.OperationConflict {
		t.Errorf("a tool's own conflict: %+v", a)
	}
}

// A tool describe can't list is refused at Init, and so are two of one
// name, a describe that sets mcp itself, a full name over its bound, and
// a handler of the operation call, before or after the tools.
func TestToolsDescribeCantList(t *testing.T) {
	bad := []prx.ToolInfo{
		{Name: "Search", Description: "x", Input: search.Input, Access: "a:read", Place: prx.PlaceRepo},
		{Name: "search", Input: search.Input, Access: "a:read", Place: prx.PlaceRepo},
		{Name: "search", Description: "x", Input: search.Input, Place: prx.PlaceRepo},
		{Name: "search", Description: "x", Input: search.Input, Access: "a:read", Place: "Group"},
		{Name: "search", Description: "x", Input: json.RawMessage(`[]`), Access: "a:read", Place: prx.PlaceRepo},
		{Name: "search", Description: "x", Input: search.Input, Output: json.RawMessage(`"no"`), Access: "a:read", Place: prx.PlaceRepo},
	}
	for _, info := range bad {
		if _, err := plugin.New(empty, plugin.Tool(info, searchTool)); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%+v: %v", info, err)
		}
	}

	if _, err := plugin.New(empty, plugin.Tool(search, nil)); !errors.Is(err, prx.ErrTool) {
		t.Errorf("no function: %v", err)
	}

	if _, err := plugin.New(empty, plugin.Tool(search, searchTool), plugin.Tool(search, searchTool)); !errors.Is(err, prx.ErrTool) {
		t.Errorf("two of one name: %v", err)
	}

	handler := func(string, []byte) ([]byte, error) { return []byte(`{}`), nil }

	for name, opts := range map[string][]plugin.Option{
		"a handler before the tools": {plugin.Handle(prx.CallOperation, handler), plugin.Tool(search, searchTool)},
		"a handler after the tools":  {plugin.Tool(search, searchTool), plugin.Handle(prx.CallOperation, handler)},
		"a handler alone":            {plugin.Handle(prx.CallOperation, handler)},
	} {
		if _, err := plugin.New(empty, opts...); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%s: %v", name, err)
		}
	}

	for name, base := range map[string]map[string]any{
		"a describe with its own mcp": {"name": "wiki", "mcp": map[string]any{}},
		"a full name over its bound":  {"name": strings.Repeat("w", prx.MaxToolName-len(search.Name))},
	} {
		p, err := plugin.New(empty, plugin.Describe(base), plugin.Tool(search, searchTool))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := p.Describe(); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
