package hosttest_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

// madeWrite is a write the host made under a call's key: the digest of
// the host call, and the host's answer.
type madeWrite struct {
	digest string
	answer prx.HostAnswer
}

// putNote is the host call that writes the reference plugin's own record.
var putNote = prx.HostCall{Call: "records.put", Key: "note", Body: json.RawMessage(`"x"`)}

func (*kitHost) Write(testing.TB) prx.HostCall { return putNote }

func (h *kitHost) Writes(testing.TB) int { return h.writes }

func (h *kitHost) Calls(testing.TB) int { return h.calls }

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

	scope := strings.Join([]string{string(as), hosttest.Name, tool, prx.PlaceInstance, key}, "\x00")
	if k, ok := h.kept[scope]; ok && info.Writes {
		if k.input != string(input) {
			return hosttest.Operated{Code: prx.OperationConflict}
		}

		return k.answer
	}

	got, answered := h.operate(tb, info, schemas, as, input, key, scope)

	if info.Writes && answered {
		if h.kept == nil {
			h.kept = map[string]keptCall{}
		}

		h.kept[scope] = keptCall{input: string(input), answer: got}
	}

	return got
}

// operate runs the call through the kit, its host calls made as the
// caller, and checks its answer. It says whether the plugin answered at
// all: a call that crashed holds no key.
func (h *kitHost) operate(tb testing.TB, info prx.ToolInfo, schemas prx.ToolSchemas, as hosttest.Viewer, input json.RawMessage, key, scope string) (o hosttest.Operated, answered bool) {
	tb.Helper()

	h.calls++

	k, err := plugin.NewKit(hosttest.App, func(c prx.HostCall) prx.HostAnswer { return h.answer(info, as, scope, c) }, nil, hosttest.Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	defer func() {
		if r := recover(); r != nil {
			o, answered = hosttest.Operated{Code: prx.OperationFailed}, false
		}
	}()

	a, err := k.Operate(prx.OperationCall{
		Tool: info.Name, Input: input, Place: prx.Place{Kind: prx.PlaceInstance, ID: "one"},
		Caller: prx.Caller{Subject: string(as), Role: string(as)}, IdempotencyKey: key,
	})

	switch {
	case err != nil, a.Check() != nil:
		return hosttest.Operated{Code: prx.OperationFailed}, true
	case a.Error != nil:
		return hosttest.Operated{Code: prx.OperationCodeOf(a.Error.Code)}, true
	case schemas.CheckOutput(a.Output) != nil:
		return hosttest.Operated{Code: prx.OperationFailed}, true
	}

	return hosttest.Operated{Output: a.Output}, true
}

// answer is the host's answer to a host call, made as the caller: a write
// for a writing tool alone, made once for the call's key and the host
// call's id, the same write asked again answered as it was, and another
// under the same id refused.
func (h *kitHost) answer(info prx.ToolInfo, as hosttest.Viewer, scope string, c prx.HostCall) prx.HostAnswer {
	switch {
	case c.Call == prx.HostRequire:
		return prx.HostAnswer{Answer: json.RawMessage(strconv.FormatBool(holds(as, c.Key)))}
	case c.Call != putNote.Call:
		return prx.HostAnswer{Error: "no such call"}
	case !info.Writes:
		return prx.HostAnswer{Error: "the tool doesn't write"}
	case c.ID == "":
		return prx.HostAnswer{Error: "a write without an id"}
	}

	raw, _ := json.Marshal(c) //nolint:errcheck,errchkjson // strings and JSON
	sum := sha256.Sum256(raw)
	digest, wk := hex.EncodeToString(sum[:]), scope+"\x00"+c.ID

	if m, ok := h.made[wk]; ok {
		if m.digest != digest {
			return prx.HostAnswer{Error: prx.OperationConflict}
		}

		return m.answer
	}

	h.writes++
	a := prx.HostAnswer{Answer: json.RawMessage(`true`)}

	if h.made == nil {
		h.made = map[string]madeWrite{}
	}

	h.made[wk] = madeWrite{digest: digest, answer: a}

	return a
}

// Handled runs the plugin's own call on its command line, as a host that
// runs each round as a program does, every round with the answers of the
// rounds before.
func (h *kitHost) Handled(tb testing.TB, as hosttest.Viewer, in json.RawMessage) (json.RawMessage, bool) {
	tb.Helper()

	p, err := plugin.New(hosttest.App, hosttest.Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	req := map[string]any{"request": in}

	for range 8 {
		body, err := json.Marshal(req)
		if err != nil {
			tb.Fatal(err)
		}

		var out bytes.Buffer
		if p.Main([]string{hosttest.CallRounds}, bytes.NewReader(body), &out) != 0 {
			return nil, false
		}

		var asks struct {
			Host []prx.HostCall `json:"host"`
		}

		if err := json.Unmarshal(out.Bytes(), &asks); err != nil || len(asks.Host) == 0 {
			return out.Bytes(), err == nil
		}

		answers, _ := req["host_answers"].([]prx.HostAnswer) //nolint:errcheck // none in the first round

		for _, c := range asks.Host {
			a := h.answer(prx.ToolInfo{}, as, "", c)
			a.Call, a.ID = c.Call, c.ID
			answers = append(answers, a)
		}

		req["host_answers"] = answers
	}

	return nil, false
}
