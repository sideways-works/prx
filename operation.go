package prx

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// CallOperation is the call that runs one of a plugin's tools: the
// operations it adds to its host's API, which a host may also offer as
// commands and as MCP tools.
const CallOperation = "operation"

// The places a tool runs at: a repository, an org, or the host itself.
const (
	PlaceRepo     = "repo"
	PlaceOrg      = "org"
	PlaceInstance = "instance"
)

// Place is where a tool runs, as the host resolved it before the call:
// its kind, the record's id, and what the host tells the plugin of it, as
// a page's props.
type Place struct {
	Kind  string            `json:"kind"`
	ID    string            `json:"id,omitempty"`
	Props map[string]string `json:"props,omitempty"`
}

// OperationCall is what the host sends a tool: its name, the caller's
// input as the tool's input schema checked it, where it runs and who
// calls it, and for a writing tool the caller's idempotency key. A
// round after host calls carries their answers in HostAnswers. The
// plugin never sees a credential of the caller's.
type OperationCall struct {
	Protocol       int             `json:"protocol"`
	Tool           string          `json:"tool"`
	Input          json.RawMessage `json:"input"`
	Place          Place           `json:"place"`
	Caller         Caller          `json:"caller"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	HostAnswers    []HostAnswer    `json:"host_answers,omitempty"`
}

// OperationAnswer is the tool's: its output, which the host checks
// against the tool's output schema; host calls to make first, after which
// the tool runs again with their answers; or its refusal.
type OperationAnswer struct {
	Output json.RawMessage `json:"output,omitempty"`
	Host   []HostCall      `json:"host,omitempty"`
	Error  *OperationError `json:"error,omitempty"`
}

// The codes a tool refuses a call with. A host says each in the caller's
// words; invalid and not_found leave the caller to change the call,
// conflict to try again after reading anew, failed to tell an admin.
const (
	OperationInvalid  = "invalid"
	OperationNotFound = "not_found"
	OperationConflict = "conflict"
	OperationFailed   = "failed"
)

// OperationError is a tool's refusal of a call: a code and, for the
// host's log, why.
type OperationError struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

func (e *OperationError) Error() string { return e.Code + ": " + e.Message }

// MCP is what a plugin offers agents, describe's mcp: its tools.
type MCP struct {
	Tools []ToolInfo `json:"tools,omitempty"`
}

// ToolInfo is one tool as describe lists it: its name, unique in the
// plugin and namespaced by the host as <plugin>.<name>; what it does; the
// JSON Schemas of its input and output; the access it needs, checked by
// the host at the place before the plugin runs; where it runs; whether it
// writes, so it takes an idempotency key; and examples a host's
// conformance check runs.
type ToolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Input       json.RawMessage `json:"input"`
	Output      json.RawMessage `json:"output,omitempty"`
	Access      string          `json:"access"`
	Place       string          `json:"place"`
	Writes      bool            `json:"writes,omitempty"`
	Examples    []ToolExample   `json:"examples,omitempty"`
}

// ToolExample is an input and the output a tool answers it with.
type ToolExample struct {
	Input  json.RawMessage `json:"input"`
	Output json.RawMessage `json:"output,omitempty"`
}

// toolName is a tool's name: words of lower-case letters and digits, each
// joined by a dot or a hyphen, as wiki.page.read's page.read.
var toolName = regexp.MustCompile(`^[a-z][a-z0-9]*([.-][a-z0-9]+)*$`)

// ErrTool is a tool describe can't list.
var ErrTool = errors.New("prx: tool")

// Check says why describe can't list the tool, or nil: a name of
// lower-case words, a description, an input schema that is an object, an
// access, a place a host knows.
func (t ToolInfo) Check() error {
	switch {
	case !toolName.MatchString(t.Name) || len(t.Name) > 64:
		return fmt.Errorf("%w %q: a name is lower-case words joined by dots or hyphens, at most 64 characters", ErrTool, t.Name)
	case t.Description == "":
		return fmt.Errorf("%w %q: it says what it does", ErrTool, t.Name)
	case t.Access == "":
		return fmt.Errorf("%w %q: it names the access it needs", ErrTool, t.Name)
	case !slices.Contains([]string{PlaceRepo, PlaceOrg, PlaceInstance}, t.Place):
		return fmt.Errorf("%w %q: it runs at a repo, an org or the instance", ErrTool, t.Name)
	}

	if !isObject(t.Input) {
		return fmt.Errorf("%w %q: its input schema is a JSON object", ErrTool, t.Name)
	}

	if t.Output != nil && !isObject(t.Output) {
		return fmt.Errorf("%w %q: its output schema is a JSON object", ErrTool, t.Name)
	}

	return nil
}

// isObject says whether raw is a JSON object.
func isObject(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage

	return json.Unmarshal(raw, &obj) == nil && obj != nil
}

// CheckTools says why describe can't list tools, or nil: each checks, and
// no two share a name.
func CheckTools(tools []ToolInfo) error {
	seen := map[string]bool{}

	for _, t := range tools {
		if err := t.Check(); err != nil {
			return err
		}

		if seen[t.Name] {
			return fmt.Errorf("%w %q: two tools have one name", ErrTool, t.Name)
		}

		seen[t.Name] = true
	}

	return nil
}
