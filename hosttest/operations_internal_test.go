package hosttest

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// opsHost offers the reference plugin's tools as hosting says, in the
// test's own process, but for the one check lax names, which it skips.
type opsHost struct {
	Host

	lax    string
	mcp    *prx.MCP
	writes int
	kept   map[string]keptCall
}

// keptCall is a writing tool's call the host keeps by its key.
type keptCall struct {
	input  string
	answer Operated
}

var opsGrants = map[Viewer][]string{Reader: {Read}, Writer: {Read, Write}} //nolint:gochecknoglobals // a table to read

var opsWrite = prx.HostCall{Call: "records.put", Key: "note", Body: json.RawMessage(`"x"`)} //nolint:gochecknoglobals // a fixture

func (h *opsHost) Write(testing.TB) prx.HostCall { return opsWrite }

func (h *opsHost) Writes(testing.TB) int { return h.writes }

// install reads the plugin's describe as a host does at install, and
// refuses an mcp that doesn't check.
func (h *opsHost) install(tb testing.TB) *prx.MCP {
	tb.Helper()

	if h.mcp != nil {
		return h.mcp
	}

	p, err := plugin.New(App, Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		tb.Fatal(err)
	}

	var d struct {
		Name string  `json:"name"`
		MCP  prx.MCP `json:"mcp"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		tb.Fatal(err)
	}

	if err := d.MCP.Check(d.Name, prx.ToolHost{Places: []string{prx.PlaceInstance}, Permissions: []string{Read, Write}}); err != nil {
		tb.Fatal(err)
	}

	h.mcp = &d.MCP

	return h.mcp
}

func (h *opsHost) Operate(tb testing.TB, tool string, as Viewer, input json.RawMessage, key string) Operated {
	tb.Helper()

	mcp := h.install(tb)

	i := slices.IndexFunc(mcp.Tools, func(t prx.ToolInfo) bool { return t.Name == tool })
	if i < 0 {
		if h.lax == "notfound" {
			return Operated{Code: prx.OperationFailed}
		}

		return Operated{Code: prx.OperationNotFound}
	}

	info := mcp.Tools[i]

	schemas, err := info.Schemas()
	if err != nil {
		tb.Fatal(err)
	}

	if code := h.refuses(info, schemas, as, input, key); code != "" {
		return Operated{Code: code}
	}

	scope := strings.Join([]string{string(as), tool, prx.PlaceInstance, key}, "\x00")
	if k, ok := h.kept[scope]; ok && info.Writes && h.lax != "once" {
		if k.input != string(input) {
			return Operated{Code: prx.OperationConflict}
		}

		return k.answer
	}

	got := h.run(tb, info, schemas, as, input, key)

	if info.Writes {
		if h.kept == nil {
			h.kept = map[string]keptCall{}
		}

		h.kept[scope] = keptCall{input: string(input), answer: got}
	}

	return got
}

// refuses is the code the host refuses the call with before the plugin
// runs, or "".
func (h *opsHost) refuses(info prx.ToolInfo, schemas prx.ToolSchemas, as Viewer, input json.RawMessage, key string) string {
	switch {
	case h.lax != "access" && !slices.Contains(opsGrants[as], info.Access):
		return prx.OperationForbidden
	case h.lax != "key" && info.Writes && prx.CheckIdempotencyKey(key) != nil:
		return prx.OperationInvalid
	case h.lax != "input" && schemas.CheckInput(input) != nil:
		return prx.OperationInvalid
	}

	return ""
}

// run makes the call on the plugin's command line, as a host that runs
// each round as a program does, every round with the answers of the
// rounds before but where lax is "rounds".
func (h *opsHost) run(tb testing.TB, info prx.ToolInfo, schemas prx.ToolSchemas, as Viewer, input json.RawMessage, key string) Operated {
	tb.Helper()

	p, err := plugin.New(App, Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	place := prx.PlaceInstance
	if h.lax == "place" {
		place = prx.PlaceOrg
	}

	call := prx.OperationCall{
		Protocol: prx.OperationProtocol, Tool: info.Name, Input: input, Place: prx.Place{Kind: place, ID: "one"},
		Caller: prx.Caller{Subject: string(as), Role: string(as)}, IdempotencyKey: key,
	}

	for range 8 {
		a, ok := operateOnce(tb, p, call)

		switch {
		case !ok:
			return Operated{Code: prx.OperationFailed}
		case len(a.Host) > 0:
			if h.lax == "rounds" {
				call.HostAnswers = nil
			}

			for _, c := range a.Host {
				call.HostAnswers = append(call.HostAnswers, h.answer(info, as, c))
			}

			continue
		case a.Error != nil:
			return Operated{Code: prx.OperationCodeOf(a.Error.Code)}
		case h.lax != "output" && schemas.CheckOutput(a.Output) != nil:
			return Operated{Code: prx.OperationFailed}
		}

		return Operated{Output: a.Output}
	}

	return Operated{Code: prx.OperationFailed}
}

// operateOnce runs one round of the call, and says whether its answer
// keeps the contract.
func operateOnce(tb testing.TB, p *plugin.Plugin, call prx.OperationCall) (prx.OperationAnswer, bool) {
	tb.Helper()

	in, err := json.Marshal(call)
	if err != nil {
		tb.Fatal(err)
	}

	var out bytes.Buffer
	if p.Main([]string{prx.CallOperation}, bytes.NewReader(in), &out) != 0 {
		return prx.OperationAnswer{}, false
	}

	var a prx.OperationAnswer
	if err := json.Unmarshal(out.Bytes(), &a); err != nil {
		return prx.OperationAnswer{}, false
	}

	return a, a.Check() == nil
}

// answer is the host's answer to a tool's host call, made as the caller:
// the write for a writing tool alone.
func (h *opsHost) answer(info prx.ToolInfo, as Viewer, c prx.HostCall) prx.HostAnswer {
	a := prx.HostAnswer{Call: c.Call, ID: c.ID}

	switch {
	case c.Call == prx.HostRequire:
		a.Answer = json.RawMessage(strconv.FormatBool(slices.Contains(opsGrants[as], c.Key)))
	case c.Call != opsWrite.Call:
		a.Error = "no such call"
	case !info.Writes && h.lax != "readonly":
		a.Error = "the tool doesn't write"
	default:
		h.writes++
		a.Answer = json.RawMessage(`true`)
	}

	return a
}

// A host that offers tools as hosting says passes the checks.
func TestTheOperationsChecksPassAConformingHost(t *testing.T) {
	operations(&opsHost{})(t)
}

// A host that skips one of its checks of a tool's call fails the kit.
func TestTheOperationsChecksFailALaxHost(t *testing.T) {
	for lax, check := range map[string]func(Operations) func(testing.TB){
		"place":    opsRun,
		"access":   opsAccess,
		"input":    opsInput,
		"output":   opsOutput,
		"notfound": opsNotFound,
		"key":      opsKey,
		"once":     opsOnce,
		"readonly": opsReadOnly,
		"rounds":   opsReadOnly,
	} {
		if !fails(check(&opsHost{lax: lax})) {
			t.Errorf("the kit passes a host that skips the %s check", lax)
		}

		if fails(check(&opsHost{})) {
			t.Errorf("the %s check fails a host that conforms", lax)
		}
	}
}

// A host that doesn't offer tools has the checks skipped.
func TestTheOperationsChecksSkipAHostWithoutTools(t *testing.T) {
	t.Run("skipped", func(t *testing.T) {
		operations(counterHost{})(t)
		t.Error("the checks ran for a host that doesn't offer tools")
	})
}
