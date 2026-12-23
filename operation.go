package prx

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// CallOperation is the call that runs one of a plugin's tools: the
// operations it adds to its host's API, which a host may also offer as
// commands and as MCP tools.
const CallOperation = "operation"

// OperationProtocol is the version of the operation contract this prx
// speaks: the shape of describe's mcp, of [OperationCall] and of
// [OperationAnswer]. It moves on its own, apart from [Protocol]. A plugin
// says its version in describe's mcp.protocol; a host refuses one it
// doesn't know and sends the plugin's version in every call, which the
// plugin's runtime refuses when it isn't its own.
const OperationProtocol = 1

// Names hosts give the same places: a repository, an org, the host
// itself. A place is a kind of the host's own records, and each host
// lists those it offers tools at; prx checks a place's form alone
// ([ToolInfo.Check]).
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

// OperationCall is what the host sends a tool: the operation contract's
// version ([OperationProtocol], the plugin's own), the tool's name, the
// caller's input as the tool's input schema checked it, where it runs and
// who calls it, and for a writing tool the caller's idempotency key. A
// round after host calls carries in HostAnswers the answers of every
// round so far. The plugin never sees a credential of the caller's.
type OperationCall struct {
	Protocol       int             `json:"protocol"`
	Tool           string          `json:"tool"`
	Input          json.RawMessage `json:"input"`
	Place          Place           `json:"place"`
	Caller         Caller          `json:"caller"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	HostAnswers    []HostAnswer    `json:"host_answers,omitempty"`
}

// Answer is the host's answer to the host call of that name and id an
// earlier round asked, and whether there is one: the same call and id a
// later round's answer takes the place of.
func (c OperationCall) Answer(call, id string) (HostAnswer, bool) {
	i := slices.IndexFunc(c.HostAnswers, func(a HostAnswer) bool { return a.Call == call && a.ID == id })
	if i < 0 {
		return HostAnswer{}, false
	}

	return c.HostAnswers[i], true
}

// OperationAnswer is the tool's, exactly one of: its output, a JSON
// object the host checks against the tool's output schema; host calls to
// make first, after which the tool runs again with their answers; or its
// refusal. An answer with none, or with more than one, is the tool's
// failure, and a host answers it as [OperationFailed].
type OperationAnswer struct {
	Output json.RawMessage `json:"output,omitempty"`
	Host   []HostCall      `json:"host,omitempty"`
	Error  *OperationError `json:"error,omitempty"`
}

// The bounds on an operation: its input and its output, as JSON, are at
// most a route's body. A host refuses a larger input as invalid, without
// a call, and answers a larger output as failed.
const (
	MaxOperationInput  = 1 << 20
	MaxOperationOutput = 1 << 20
)

// ErrOperation is an operation's call or answer that breaks the contract.
var ErrOperation = errors.New("prx: operation")

// Check says why the answer breaks the contract, or nil: it holds exactly
// one of an output, host calls and an error, an output at most
// [MaxOperationOutput], an error of a code a tool answers with.
func (a OperationAnswer) Check() error {
	set := 0

	for _, has := range []bool{len(a.Output) > 0, len(a.Host) > 0, a.Error != nil} {
		if has {
			set++
		}
	}

	switch {
	case set == 0:
		return fmt.Errorf("%w: the answer holds no output, no host call and no error", ErrOperation)
	case set > 1:
		return fmt.Errorf("%w: the answer holds more than one of an output, host calls and an error", ErrOperation)
	case len(a.Output) > MaxOperationOutput:
		return fmt.Errorf("%w: the output is %d bytes, at most %d", ErrOperation, len(a.Output), MaxOperationOutput)
	case a.Error != nil && OperationCodeOf(a.Error.Code) != a.Error.Code:
		return fmt.Errorf("%w: no tool answers the code %q", ErrOperation, a.Error.Code)
	}

	return nil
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

// OperationForbidden is the host's refusal of a caller who lacks a tool's
// access at its place, before the plugin runs. A tool never answers it:
// access is the host's to check.
const OperationForbidden = "forbidden"

// OperationCodes are the codes a tool answers with.
var OperationCodes = []string{OperationInvalid, OperationNotFound, OperationConflict, OperationFailed} //nolint:gochecknoglobals // a list to read

// OperationCodeOf is a tool's code as a host reads it: one it doesn't
// know is [OperationFailed].
func OperationCodeOf(code string) string {
	if slices.Contains(OperationCodes, code) {
		return code
	}

	return OperationFailed
}

// OperationError is a tool's refusal of a call: a code and, for the
// host's log, why.
type OperationError struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

func (e *OperationError) Error() string { return e.Code + ": " + e.Message }

// MaxIdempotencyKey bounds an idempotency key, in bytes.
const MaxIdempotencyKey = 255

// CheckIdempotencyKey says why key isn't an idempotency key, or nil: 1 to
// [MaxIdempotencyKey] characters of visible ASCII, no space among them.
func CheckIdempotencyKey(key string) error {
	if key == "" || len(key) > MaxIdempotencyKey {
		return fmt.Errorf("%w: an idempotency key is 1 to %d characters", ErrOperation, MaxIdempotencyKey)
	}

	for i := range len(key) {
		if key[i] < '!' || key[i] > '~' {
			return fmt.Errorf("%w: an idempotency key is visible ASCII, without spaces", ErrOperation)
		}
	}

	return nil
}

// MCP is what a plugin offers agents, describe's mcp: the operation
// contract's version and its tools.
type MCP struct {
	Protocol int        `json:"protocol"`
	Tools    []ToolInfo `json:"tools,omitempty"`
}

// The bounds on a plugin's tools: how many it has, how long a tool's full
// name (<plugin>.<tool>) and its description are, and how many examples
// a tool gives, each of an input and an output of at most
// MaxToolExampleBytes.
const (
	MaxTools            = 64
	MaxToolName         = 64
	MaxToolDescription  = 2048
	MaxToolExamples     = 8
	MaxToolExampleBytes = 16 << 10
)

// ToolInfo is one tool as describe lists it: its name, unique in the
// plugin and namespaced by the host as <plugin>.<name>; what it does; the
// JSON Schemas of its input and output ([Schema]); the access it needs, a
// permission the plugin's manifest declares, checked by the host at the
// place before the plugin runs; the kind of place it runs at; whether it
// writes, so it takes an idempotency key, and the write scopes of the
// manifest's writes it writes the host's data with (none when it writes
// its own records alone); and examples for callers to read, each checked
// against the schemas. A host never runs an example.
type ToolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Input       json.RawMessage `json:"input"`
	Output      json.RawMessage `json:"output,omitempty"`
	Access      string          `json:"access"`
	Place       string          `json:"place"`
	Writes      bool            `json:"writes,omitempty"`
	Scopes      []string        `json:"scopes,omitempty"`
	Examples    []ToolExample   `json:"examples,omitempty"`
}

// ToolExample is an input and the output a tool answers it with.
type ToolExample struct {
	Input  json.RawMessage `json:"input"`
	Output json.RawMessage `json:"output,omitempty"`
}

var (
	// toolName is a tool's name: words of lower-case letters and digits,
	// each joined by a dot or a hyphen, as wiki.page.read's page.read.
	toolName = regexp.MustCompile(`^[a-z][a-z0-9]*([.-][a-z0-9]+)*$`)
	// placeKind is a place's kind: lower-case words joined by
	// underscores or hyphens, such as repo or merge_request.
	placeKind = regexp.MustCompile(`^[a-z][a-z0-9]*([_-][a-z0-9]+)*$`)
	// scopeName is a write scope as a host's catalog names it: words
	// joined by dots, underscores or hyphens, a colon, and more of them,
	// such as checks:write or builds.runs:start.
	scopeName = regexp.MustCompile(`^[a-z][a-z0-9]*([._-][a-z0-9]+)*:[a-z][a-z0-9]*([._-][a-z0-9]+)*$`)
)

// ErrTool is a tool describe can't list.
var ErrTool = errors.New("prx: tool")

// Check says why describe can't list the tool, or nil: a name of
// lower-case words; a description of at most [MaxToolDescription] bytes;
// input and output schemas prx reads ([ParseSchema]) whose type is
// "object"; an access written topic:action; a place's kind; scopes of a
// writing tool alone, each once; and at most [MaxToolExamples] examples
// that fit the schemas.
func (t ToolInfo) Check() error {
	switch {
	case !toolName.MatchString(t.Name) || len(t.Name) > MaxToolName:
		return fmt.Errorf("%w %q: a name is lower-case words joined by dots or hyphens, at most %d characters", ErrTool, t.Name, MaxToolName)
	case strings.TrimSpace(t.Description) == "" || len(t.Description) > MaxToolDescription:
		return fmt.Errorf("%w %q: it says what it does, in at most %d bytes", ErrTool, t.Name, MaxToolDescription)
	case !accessName.MatchString(t.Access):
		return fmt.Errorf("%w %q: its access %q is a permission, written topic:action", ErrTool, t.Name, t.Access)
	case !placeKind.MatchString(t.Place) || len(t.Place) > 32:
		return fmt.Errorf("%w %q: its place %q is a kind of the host's records, lower-case words", ErrTool, t.Name, t.Place)
	}

	if err := t.checkScopes(); err != nil {
		return err
	}

	schemas, err := t.Schemas()
	if err != nil {
		return err
	}

	return t.checkExamples(schemas)
}

func (t ToolInfo) checkScopes() error {
	if !t.Writes && len(t.Scopes) > 0 {
		return fmt.Errorf("%w %q: a tool that doesn't write names no write scope", ErrTool, t.Name)
	}

	for i, s := range t.Scopes {
		if !scopeName.MatchString(s) || len(s) > 64 {
			return fmt.Errorf("%w %q: the write scope %q is a name of the host's catalog, such as checks:write", ErrTool, t.Name, s)
		}

		if slices.Contains(t.Scopes[:i], s) {
			return fmt.Errorf("%w %q: it names the write scope %q twice", ErrTool, t.Name, s)
		}
	}

	return nil
}

func (t ToolInfo) checkExamples(schemas ToolSchemas) error {
	if len(t.Examples) > MaxToolExamples {
		return fmt.Errorf("%w %q: %d examples, at most %d", ErrTool, t.Name, len(t.Examples), MaxToolExamples)
	}

	for i, e := range t.Examples {
		if len(e.Input) > MaxToolExampleBytes || len(e.Output) > MaxToolExampleBytes {
			return fmt.Errorf("%w %q: example %d is over %d bytes", ErrTool, t.Name, i, MaxToolExampleBytes)
		}

		if err := schemas.CheckInput(e.Input); err != nil {
			return fmt.Errorf("%w %q: example %d's input: %w", ErrTool, t.Name, i, err)
		}

		if e.Output == nil {
			continue
		}

		if err := schemas.CheckOutput(e.Output); err != nil {
			return fmt.Errorf("%w %q: example %d's output: %w", ErrTool, t.Name, i, err)
		}
	}

	return nil
}

// ToolSchemas are a tool's schemas, read once, to check each call's input
// and output. Output is nil when the tool has no output schema.
type ToolSchemas struct {
	Input, Output *Schema
}

// Schemas reads the tool's schemas: each one prx reads, whose type is
// "object".
func (t ToolInfo) Schemas() (ToolSchemas, error) {
	in, err := toolSchema(t.Name, "input", t.Input)
	if err != nil {
		return ToolSchemas{}, err
	}

	s := ToolSchemas{Input: in}

	if t.Output != nil {
		if s.Output, err = toolSchema(t.Name, "output", t.Output); err != nil {
			return ToolSchemas{}, err
		}
	}

	return s, nil
}

func toolSchema(name, which string, raw json.RawMessage) (*Schema, error) {
	s, err := ParseSchema(raw)
	if err != nil {
		return nil, fmt.Errorf("%w %q: its %s schema: %w", ErrTool, name, which, err)
	}

	if !s.Object() {
		return nil, fmt.Errorf("%w %q: its %s schema's type is \"object\"", ErrTool, name, which)
	}

	return s, nil
}

// CheckInput says why in isn't an input of the tool, or nil: at most
// [MaxOperationInput], fitting the input schema.
func (s ToolSchemas) CheckInput(in json.RawMessage) error {
	if len(in) > MaxOperationInput {
		return fmt.Errorf("%w: the input is %d bytes, at most %d", ErrFit, len(in), MaxOperationInput)
	}

	return s.Input.Fits(in)
}

// CheckOutput says why out isn't an output of the tool, or nil: at most
// [MaxOperationOutput], fitting the output schema, or a JSON object for a
// tool without one.
func (s ToolSchemas) CheckOutput(out json.RawMessage) error {
	if len(out) > MaxOperationOutput {
		return fmt.Errorf("%w: the output is %d bytes, at most %d", ErrFit, len(out), MaxOperationOutput)
	}

	if s.Output == nil {
		return anyObject.Fits(out)
	}

	return s.Output.Fits(out)
}

// anyObject is the output schema of a tool without one: any object.
var anyObject = func() *Schema {
	s, err := ParseSchema(json.RawMessage(`{"type":"object"}`))
	if err != nil {
		panic(err)
	}

	return s
}()

// CheckTools says why describe can't list plugin's tools, or nil: at most
// [MaxTools], each checks, no two share a name, and each full name,
// <plugin>.<tool>, is at most [MaxToolName] characters.
func CheckTools(plugin string, tools []ToolInfo) error {
	if len(tools) > MaxTools {
		return fmt.Errorf("%w: %d tools, at most %d", ErrTool, len(tools), MaxTools)
	}

	seen := map[string]bool{}

	for _, t := range tools {
		if err := t.Check(); err != nil {
			return err
		}

		if seen[t.Name] {
			return fmt.Errorf("%w %q: two tools have one name", ErrTool, t.Name)
		}

		seen[t.Name] = true

		if full := plugin + "." + t.Name; len(full) > MaxToolName {
			return fmt.Errorf("%w %q: its full name %s is over %d characters", ErrTool, t.Name, full, MaxToolName)
		}
	}

	return nil
}

// ToolHost is what a host checks a plugin's tools against at install: the
// kinds of place it offers tools at, the permissions the plugin's
// manifest declares, and the write scopes its manifest asks for (its
// writes).
type ToolHost struct {
	Places      []string
	Permissions []string
	Scopes      []string
}

// Check says why a host refuses plugin's mcp at install, or nil: an
// operation contract's version from 1 to [OperationProtocol], tools that
// check ([CheckTools]), each at a place the host offers, needing a
// permission the manifest declares, writing with scopes the manifest asks
// for alone.
func (m MCP) Check(plugin string, h ToolHost) error {
	if m.Protocol < 1 || m.Protocol > OperationProtocol {
		return fmt.Errorf("%w: mcp.protocol %d: this host speaks 1 to %d", ErrTool, m.Protocol, OperationProtocol)
	}

	if err := CheckTools(plugin, m.Tools); err != nil {
		return err
	}

	for _, t := range m.Tools {
		switch {
		case !slices.Contains(h.Places, t.Place):
			return fmt.Errorf("%w %q: the host offers no tools at a %s", ErrTool, t.Name, t.Place)
		case !slices.Contains(h.Permissions, t.Access):
			return fmt.Errorf("%w %q: its access %s isn't a permission the manifest declares", ErrTool, t.Name, t.Access)
		}

		for _, s := range t.Scopes {
			if !slices.Contains(h.Scopes, s) {
				return fmt.Errorf("%w %q: it writes with %s, which the manifest's writes don't ask for", ErrTool, t.Name, s)
			}
		}
	}

	return nil
}
