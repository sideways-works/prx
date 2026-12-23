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

// searchTool asks the host for the pages first, then answers those whose
// title holds the words.
func searchTool(call prx.OperationCall) prx.OperationAnswer {
	if len(call.HostAnswers) == 0 {
		return prx.OperationAnswer{Host: []prx.HostCall{{Call: "docs.list", ID: "pages"}}}
	}

	var titles []string
	if err := json.Unmarshal(call.HostAnswers[0].Answer, &titles); err != nil {
		return prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationFailed, Message: err.Error()}}
	}

	var in struct {
		Q string `json:"q"`
	}

	if err := json.Unmarshal(call.Input, &in); err != nil {
		return prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationInvalid, Message: err.Error()}}
	}

	found := []string{}

	for _, t := range titles {
		if strings.Contains(t, in.Q) {
			found = append(found, t)
		}
	}

	out, err := json.Marshal(struct {
		By    string   `json:"by"`
		Pages []string `json:"pages"`
		Place string   `json:"place"`
	}{call.Caller.Subject, found, call.Place.ID})
	if err != nil {
		return prx.OperationAnswer{Error: &prx.OperationError{Code: prx.OperationFailed, Message: err.Error()}}
	}

	return prx.OperationAnswer{Output: out}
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

// A plugin's tools are listed under mcp in describe, and the operation
// call runs the one it names, in rounds of host calls.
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
	if err := json.Unmarshal(raw, &d); err != nil || d.Kind != "operation" || len(d.MCP.Tools) != 1 || d.MCP.Tools[0].Name != "page.search" || d.MCP.Tools[0].Access != "wiki:read" {
		t.Fatalf("%v: %s", err, raw)
	}

	call := prx.OperationCall{
		Protocol: prx.Protocol, Tool: "page.search", Input: json.RawMessage(`{"q":"Release"}`),
		Place: prx.Place{Kind: prx.PlaceRepo, ID: "r1", Props: map[string]string{"repo": "acme/api"}}, Caller: prx.Caller{Subject: "mara", Role: "developer"},
	}

	var first prx.OperationAnswer
	if err := json.Unmarshal(run(t, p, prx.CallOperation, call), &first); err != nil || len(first.Host) != 1 || first.Host[0].Call != "docs.list" {
		t.Fatalf("%v: %+v", err, first)
	}

	call.HostAnswers = []prx.HostAnswer{{Call: "docs.list", ID: "pages", Answer: json.RawMessage(`["Release notes","Onboarding","Release train"]`)}}

	var second prx.OperationAnswer
	if err := json.Unmarshal(run(t, p, prx.CallOperation, call), &second); err != nil {
		t.Fatal(err)
	}

	if string(second.Output) != `{"by":"mara","pages":["Release notes","Release train"],"place":"r1"}` {
		t.Errorf("%s", second.Output)
	}

	call.Tool = "page.delete"

	var missing prx.OperationAnswer
	if err := json.Unmarshal(run(t, p, prx.CallOperation, call), &missing); err != nil || missing.Error == nil || missing.Error.Code != prx.OperationNotFound {
		t.Errorf("%v: %+v", err, missing)
	}
}

// A tool describe can't list is refused at Init, and so are two of one
// name and a describe that sets mcp itself.
func TestToolsDescribeCantList(t *testing.T) {
	bad := []prx.ToolInfo{
		{Name: "Search", Description: "x", Input: search.Input, Access: "a:read", Place: prx.PlaceRepo},
		{Name: "search", Input: search.Input, Access: "a:read", Place: prx.PlaceRepo},
		{Name: "search", Description: "x", Input: search.Input, Place: prx.PlaceRepo},
		{Name: "search", Description: "x", Input: search.Input, Access: "a:read", Place: "group"},
		{Name: "search", Description: "x", Input: json.RawMessage(`[]`), Access: "a:read", Place: prx.PlaceRepo},
		{Name: "search", Description: "x", Input: search.Input, Output: json.RawMessage(`"no"`), Access: "a:read", Place: prx.PlaceRepo},
	}
	for _, info := range bad {
		if _, err := plugin.New(empty, plugin.Tool(info, searchTool)); !errors.Is(err, prx.ErrTool) {
			t.Errorf("%+v: %v", info, err)
		}
	}

	if _, err := plugin.New(empty, plugin.Tool(search, searchTool), plugin.Tool(search, searchTool)); !errors.Is(err, prx.ErrTool) {
		t.Errorf("two of one name: %v", err)
	}

	p, err := plugin.New(empty, plugin.Describe(map[string]any{"mcp": map[string]any{}}), plugin.Tool(search, searchTool))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.Describe(); !errors.Is(err, prx.ErrTool) {
		t.Errorf("a describe with its own mcp: %v", err)
	}

	if err := prx.CheckTools([]prx.ToolInfo{search, search}); !errors.Is(err, prx.ErrTool) {
		t.Errorf("CheckTools of two of one name: %v", err)
	}
}
