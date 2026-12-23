package hosttest_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/hosttest"
	"github.com/sideways-works/prx/plugin"
)

// keptCall is a writing tool's call the host keeps by its key.
type keptCall struct {
	input  string
	answer hosttest.Operated
}

// putNote is the host call that writes the reference plugin's own record.
var putNote = prx.HostCall{Call: "records.put", Key: "note", Body: json.RawMessage(`"x"`)}

func (*kitHost) Write(testing.TB) prx.HostCall { return putNote }

func (h *kitHost) Writes(testing.TB) int { return h.writes }

// tools are the reference plugin's tools as its describe lists them, the
// mcp checked as a host checks it at install.
func tools(tb testing.TB) []prx.ToolInfo {
	tb.Helper()

	p, err := plugin.New(hosttest.App, hosttest.Options()...)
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

	if err := d.MCP.Check(d.Name, prx.ToolHost{Places: []string{prx.PlaceInstance}, Permissions: []string{hosttest.Read, hosttest.Write}}); err != nil {
		tb.Fatal(err)
	}

	return d.MCP.Tools
}

func (h *kitHost) Operate(tb testing.TB, tool string, as hosttest.Viewer, input json.RawMessage, key string) hosttest.Operated {
	tb.Helper()

	all := tools(tb)

	i := slices.IndexFunc(all, func(t prx.ToolInfo) bool { return t.Name == tool })
	if i < 0 {
		return hosttest.Operated{Code: prx.OperationNotFound}
	}

	info := all[i]

	schemas, err := info.Schemas()
	if err != nil {
		tb.Fatal(err)
	}

	switch {
	case !holds(as, info.Access):
		return hosttest.Operated{Code: prx.OperationForbidden}
	case info.Writes && prx.CheckIdempotencyKey(key) != nil, schemas.CheckInput(input) != nil:
		return hosttest.Operated{Code: prx.OperationInvalid}
	}

	scope := strings.Join([]string{string(as), tool, prx.PlaceInstance, key}, "\x00")
	if k, ok := h.kept[scope]; ok && info.Writes {
		if k.input != string(input) {
			return hosttest.Operated{Code: prx.OperationConflict}
		}

		return k.answer
	}

	got := h.operate(tb, info, schemas, as, input, key)

	if info.Writes {
		if h.kept == nil {
			h.kept = map[string]keptCall{}
		}

		h.kept[scope] = keptCall{input: string(input), answer: got}
	}

	return got
}

// operate runs the call through the kit, its host calls made as the
// caller, and checks its answer.
func (h *kitHost) operate(tb testing.TB, info prx.ToolInfo, schemas prx.ToolSchemas, as hosttest.Viewer, input json.RawMessage, key string) hosttest.Operated {
	tb.Helper()

	host := plugin.HostFunc(func(c prx.HostCall) prx.HostAnswer {
		switch {
		case c.Call == prx.HostRequire:
			return prx.HostAnswer{Answer: json.RawMessage(strconv.FormatBool(holds(as, c.Key)))}
		case c.Call != putNote.Call:
			return prx.HostAnswer{Error: "no such call"}
		case !info.Writes:
			return prx.HostAnswer{Error: "the tool doesn't write"}
		}

		h.writes++

		return prx.HostAnswer{Answer: json.RawMessage(`true`)}
	})

	k, err := plugin.NewKit(hosttest.App, host, nil, hosttest.Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	a, err := k.Operate(prx.OperationCall{
		Tool: info.Name, Input: input, Place: prx.Place{Kind: prx.PlaceInstance, ID: "one"},
		Caller: prx.Caller{Subject: string(as), Role: string(as)}, IdempotencyKey: key,
	})

	switch {
	case err != nil, a.Check() != nil:
		return hosttest.Operated{Code: prx.OperationFailed}
	case a.Error != nil:
		return hosttest.Operated{Code: prx.OperationCodeOf(a.Error.Code)}
	case schemas.CheckOutput(a.Output) != nil:
		return hosttest.Operated{Code: prx.OperationFailed}
	}

	return hosttest.Operated{Output: a.Output}
}
