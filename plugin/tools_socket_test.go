//go:build !(js && wasm)

package plugin_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// Served over the socket, a tool that asks in two rounds gets both
// rounds' answers in the third.
func TestAToolOverTheSocket(t *testing.T) {
	p, err := plugin.New(empty, plugin.Tool(search, searchTool))
	if err != nil {
		t.Fatal(err)
	}

	dir, err := os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "tool-") //nolint:usetesting // a socket's path must stay short
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) }) //nolint:errcheck,gosec // the test's own directory

	sock := filepath.Join(dir, "s")

	var lc net.ListenConfig

	l, err := lc.Listen(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	served := make(chan int, 1)

	go func() { served <- p.Main([]string{"serve", sock}, nil, &bytes.Buffer{}) }()

	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}

	_ = l.Close()                                          //nolint:errcheck // one connection only
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck // a connection's own

	enc, sc := json.NewEncoder(conn), bufio.NewScanner(conn)

	in, err := json.Marshal(prx.OperationCall{Protocol: prx.OperationProtocol, Tool: "page.search", Input: json.RawMessage(`{"q":"notes"}`), Place: atRepo, Caller: prx.Caller{Subject: "mara"}})
	if err != nil {
		t.Fatal(err)
	}

	if err := enc.Encode(prx.Frame{Type: prx.FrameCall, ID: 1, Call: prx.CallOperation, In: in}); err != nil {
		t.Fatal(err)
	}

	answers := map[string]string{"pages": `["Release notes","Onboarding"]`, "owners": `{"Release notes":"lena"}`}

	for _, id := range []string{"pages", "owners"} {
		f := frame(t, sc)

		var asks []prx.HostCall
		if err := json.Unmarshal(f.Host, &asks); err != nil || f.Type != prx.FrameHost || len(asks) != 1 || asks[0].ID != id {
			t.Fatalf("round %s: %v %+v", id, err, f)
		}

		a, err := json.Marshal([]prx.HostAnswer{{Call: asks[0].Call, ID: id, Answer: json.RawMessage(answers[id])}})
		if err != nil {
			t.Fatal(err)
		}

		if err := enc.Encode(prx.Frame{Type: prx.FrameAnswers, ID: 1, HostAnswers: a}); err != nil {
			t.Fatal(err)
		}
	}

	f := frame(t, sc)

	var a prx.OperationAnswer
	if err := json.Unmarshal(f.Out, &a); err != nil || string(a.Output) != `{"by":"mara","pages":{"Release notes":"lena"},"place":"r1"}` {
		t.Errorf("%v: %+v", err, f)
	}

	_ = conn.Close() //nolint:errcheck // the host is done

	if code := <-served; code != 0 {
		t.Errorf("serve exited %d", code)
	}
}

func frame(t *testing.T, sc *bufio.Scanner) prx.Frame {
	t.Helper()

	if !sc.Scan() {
		t.Fatalf("no frame: %v", sc.Err())
	}

	var f prx.Frame
	if err := json.Unmarshal(sc.Bytes(), &f); err != nil {
		t.Fatal(err)
	}

	return f
}
