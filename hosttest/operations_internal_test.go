package hosttest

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
	"github.com/sideways-works/prx/plugin"
)

// opsHost offers the tools plugin's tools, and runs its own calls, as
// hosting says, in the test's own process and on the plugin's command
// line, but for the one check lax names, which it skips.
type opsHost struct {
	Host

	lax    string
	mcp    *prx.MCP
	writes int
	calls  int
	kept   map[string]keptCall
	made   map[string]madeWrite
}

// keptCall is a writing tool's call the host keeps by its key.
type keptCall struct {
	input  string
	answer Operated
}

// madeWrite is a write the host made under a call's key: the digest of
// the host call, and the host's answer.
type madeWrite struct {
	digest string
	answer prx.HostAnswer
}

var opsGrants = map[Viewer][]string{Reader: {Read}, Writer: {Read, Write}} //nolint:gochecknoglobals // a table to read

var opsWrite = prx.HostCall{Call: "records.put", Key: "note", Body: json.RawMessage(`"x"`)} //nolint:gochecknoglobals // a fixture

func (h *opsHost) Write(testing.TB) prx.HostCall { return opsWrite }

func (h *opsHost) Writes(testing.TB) int { return h.writes }

func (h *opsHost) Calls(testing.TB) int { return h.calls }

// install reads the plugin's describe as a host does at install, and
// refuses an mcp that doesn't check.
func (h *opsHost) install(tb testing.TB) *prx.MCP {
	tb.Helper()

	if h.mcp != nil {
		return h.mcp
	}

	p, err := plugin.New(ToolsApp, ToolsOptions()...)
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

	scope := strings.Join([]string{string(as), ToolsName, tool, prx.PlaceInstance, key}, "\x00")
	if k, ok := h.kept[scope]; ok && info.Writes && h.lax != "once" {
		if k.input != string(input) {
			return Operated{Code: prx.OperationConflict}
		}

		return k.answer
	}

	got, answered := h.run(tb, info, schemas, as, input, key, scope)

	if info.Writes && (answered || h.lax == "keepkey") {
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
// rounds before but where lax is "rounds". It says whether the plugin
// answered at all: a call that crashed holds no key.
func (h *opsHost) run(tb testing.TB, info prx.ToolInfo, schemas prx.ToolSchemas, as Viewer, input json.RawMessage, key, scope string) (Operated, bool) {
	tb.Helper()

	h.calls++

	place := prx.PlaceInstance
	if h.lax == "place" {
		place = prx.PlaceOrg
	}

	call := prx.OperationCall{
		Protocol: prx.OperationProtocol, Tool: info.Name, Input: input, Place: prx.Place{Kind: place, ID: "one"},
		Caller: prx.Caller{Subject: string(as), Role: string(as)}, IdempotencyKey: key,
	}

	for range 8 {
		var a prx.OperationAnswer

		raw, ok := runOnce(tb, prx.CallOperation, call)
		if ok && json.Unmarshal(raw, &a) == nil && a.Check() == nil {
			switch {
			case len(a.Host) > 0:
				call.HostAnswers = h.answers(call.HostAnswers, a.Host, func(c prx.HostCall) prx.HostAnswer { return h.answer(info, as, scope, c) })

				continue
			case a.Error != nil:
				return Operated{Code: prx.OperationCodeOf(a.Error.Code)}, true
			case h.lax != "output" && schemas.CheckOutput(a.Output) != nil:
				return Operated{Code: prx.OperationFailed}, true
			}

			return Operated{Output: a.Output}, true
		}

		return Operated{Code: prx.OperationFailed}, ok
	}

	return Operated{Code: prx.OperationFailed}, true
}

// answers are the answers of the rounds so far with those of asks:
// every round's, but where lax is "rounds", the last alone.
func (h *opsHost) answers(kept []prx.HostAnswer, asks []prx.HostCall, answer func(prx.HostCall) prx.HostAnswer) []prx.HostAnswer {
	if h.lax == "rounds" {
		kept = nil
	}

	for _, c := range asks {
		kept = append(kept, answer(c))
	}

	return kept
}

// runOnce runs one round of a call on the plugin's command line, and says
// whether the plugin answered: a crash is no answer.
func runOnce(tb testing.TB, name string, call any) (out []byte, ok bool) {
	tb.Helper()

	in, err := json.Marshal(call)
	if err != nil {
		tb.Fatal(err)
	}

	p, err := plugin.New(ToolsApp, ToolsOptions()...)
	if err != nil {
		tb.Fatal(err)
	}

	defer func() {
		if r := recover(); r != nil {
			out, ok = nil, false
		}
	}()

	var buf bytes.Buffer
	if p.Main([]string{name}, bytes.NewReader(in), &buf) != 0 {
		return nil, false
	}

	return buf.Bytes(), true
}

// answer is the host's answer to a tool's host call, made as the caller:
// the write for a writing tool alone, made once for the call's key and
// the host call's id, the same write asked again answered as it was, and
// another under the same id refused.
func (h *opsHost) answer(info prx.ToolInfo, as Viewer, scope string, c prx.HostCall) prx.HostAnswer {
	a := prx.HostAnswer{Call: c.Call, ID: c.ID}

	switch {
	case c.Call == prx.HostRequire:
		a.Answer = json.RawMessage(strconv.FormatBool(slices.Contains(opsGrants[as], c.Key)))

		return a
	case c.Call != opsWrite.Call:
		a.Error = "no such call"

		return a
	case !info.Writes && h.lax != "readonly":
		a.Error = "the tool doesn't write"

		return a
	case c.ID == "":
		a.Error = "a write without an id"

		return a
	}

	raw, _ := json.Marshal(c) //nolint:errcheck,errchkjson // strings and JSON
	sum := sha256.Sum256(raw)
	digest, wk := hex.EncodeToString(sum[:]), scope+"\x00"+c.ID

	if m, ok := h.made[wk]; ok && h.lax != "writekey" {
		if m.digest != digest {
			a.Error = prx.OperationConflict
		} else {
			a = m.answer
		}

		return a
	}

	h.writes++
	a.Answer = json.RawMessage(`true`)

	if h.made == nil {
		h.made = map[string]madeWrite{}
	}

	h.made[wk] = madeWrite{digest: digest, answer: a}

	return a
}

// Handled runs CallRounds on the plugin's command line, its rounds as
// run's.
func (h *opsHost) Handled(tb testing.TB, as Viewer, in json.RawMessage) (json.RawMessage, bool) {
	tb.Helper()

	req := map[string]any{"request": in}

	var answers []prx.HostAnswer

	for range 8 {
		if answers != nil {
			req["host_answers"] = answers
		}

		raw, ok := runOnce(tb, CallRounds, req)
		if !ok {
			return nil, false
		}

		var asks struct {
			Host []prx.HostCall `json:"host"`
		}

		if err := json.Unmarshal(raw, &asks); err != nil || len(asks.Host) == 0 {
			return raw, err == nil
		}

		answers = h.answers(answers, asks.Host, func(c prx.HostCall) prx.HostAnswer {
			return h.answer(prx.ToolInfo{}, as, "", c)
		})
	}

	return nil, false
}

// A host that offers tools, and runs a plugin's own calls, as hosting
// says passes the checks.
func TestTheOperationsChecksPassAConformingHost(t *testing.T) {
	operations(&opsHost{})(t)
	rounds(&opsHost{})(t)
}

// failure is a check's failures, by their words.
func failure(check func(testing.TB)) (bool, string) {
	r := &recorder{}
	done := make(chan struct{})

	go func() {
		defer close(done)

		check(r)
	}()

	<-done

	return r.failed, strings.Join(r.said, "\n")
}

// A host that skips one of its checks of a tool's call fails the kit, and
// one that refuses a call only once the plugin ran fails it for the call.
func TestTheOperationsChecksFailALaxHost(t *testing.T) {
	for lax, c := range map[string]struct {
		check func(Operations) func(testing.TB)
		says  string
	}{
		"place":    {check: opsRun},
		"access":   {check: opsAccess, says: "without a call"},
		"input":    {check: opsInput, says: "without a call"},
		"key":      {check: opsKey, says: "without a call"},
		"output":   {check: opsOutput},
		"notfound": {check: opsNotFound},
		"once":     {check: opsOnce},
		"readonly": {check: opsReadOnly},
		"rounds":   {check: opsReadOnly},
		"writekey": {check: opsCrash, says: "want 1"},
		"keepkey":  {check: opsCrash, says: "the key free again"},
	} {
		failed, said := failure(c.check(&opsHost{lax: lax}))
		if !failed || !strings.Contains(said, c.says) {
			t.Errorf("the kit passes a host that skips the %s check, or fails it for another reason: %s", lax, said)
		}

		if failed, said := failure(c.check(&opsHost{})); failed {
			t.Errorf("the %s check fails a host that conforms: %s", lax, said)
		}
	}

	if !fails(rounds(&opsHost{lax: "rounds"})) {
		t.Error("the kit passes a host that gives a plugin's own call the last round's answers alone")
	}
}

// A host that doesn't offer tools has the checks skipped.
func TestTheOperationsChecksSkipAHostWithoutTools(t *testing.T) {
	t.Run("skipped", func(t *testing.T) {
		operations(counterHost{})(t)
		t.Error("the checks ran for a host that doesn't offer tools")
	})
}
