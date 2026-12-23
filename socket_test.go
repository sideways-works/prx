package prx_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sideways-works/prx"
)

var errNoCall = errors.New("no such call")

// hostEnd listens where Serve dials and answers the plugin's end of
// the connection, its frames read one line each.
func hostEnd(t *testing.T, handle prx.CallHandler) (net.Conn, *json.Encoder, *bufio.Scanner, chan error) {
	t.Helper()

	dir, err := os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "ui-") //nolint:usetesting // a socket's path must stay short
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

	served := make(chan error, 1)

	go func() { served <- prx.Serve(sock, handle) }()

	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}

	_ = l.Close() //nolint:errcheck // one connection only

	t.Cleanup(func() { _ = conn.Close() }) //nolint:errcheck // the test is over

	_ = conn.SetDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck // a connection's own

	return conn, json.NewEncoder(conn), bufio.NewScanner(conn), served
}

func next(t *testing.T, sc *bufio.Scanner) prx.Frame {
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

// One connection serves calls at once: a call waiting for its host
// answers doesn't hold up another, the answers carry the call's id, and
// a handler's failure, can't-tell and panic each end only their call.
func TestServeAnswersCallsAtOnceOverOneConnection(t *testing.T) {
	conn, enc, sc, served := hostEnd(t, func(call string, in []byte) ([]byte, error) {
		switch call {
		case "asks":
			if strings.Contains(string(in), "host_answers") {
				return []byte(`{"got":` + string(in) + `}`), nil
			}

			return []byte(`{"host":[{"call":"state.get","key":"k"}]}`), nil
		case "plain":
			return []byte(`{"plain":true}`), nil
		case "cant":
			return nil, prx.ErrCantTell
		case "panic":
			panic("boom")
		}

		return nil, errNoCall
	})

	for _, f := range []prx.Frame{
		{Type: prx.FrameCall, ID: 1, Call: "asks", In: json.RawMessage(`{"a":1}`)},
		{Type: prx.FrameCall, ID: 2, Call: "plain", In: json.RawMessage(`{}`)},
		{Type: prx.FrameCall, ID: 3, Call: "cant", In: json.RawMessage(`{}`)},
		{Type: prx.FrameCall, ID: 4, Call: "panic", In: json.RawMessage(`{}`)},
		{Type: prx.FrameCall, ID: 5, Call: "nope", In: json.RawMessage(`{}`)},
	} {
		if err := enc.Encode(f); err != nil {
			t.Fatal(err)
		}
	}

	got := map[uint64]prx.Frame{}
	for len(got) < 5 {
		f := next(t, sc)
		got[f.ID] = f

		if f.ID == 1 && len(f.Host) > 0 {
			delete(got, 1)

			if err := enc.Encode(prx.Frame{Type: prx.FrameAnswers, ID: 1, HostAnswers: json.RawMessage(`[{"call":"state.get","id":"x","answer":7}]`)}); err != nil {
				t.Fatal(err)
			}
		}
	}

	if s := string(got[1].Out); !strings.Contains(s, `"a":1`) || !strings.Contains(s, `"answer":7`) {
		t.Errorf("the call with host answers: %+v", got[1])
	}

	if string(got[2].Out) != `{"plain":true}` {
		t.Errorf("the plain call: %+v", got[2])
	}

	if got[3].Exit != 3 || got[4].Exit != 1 || !strings.Contains(got[4].Error, "panicked") || got[5].Exit != 1 {
		t.Errorf("the failures: %+v %+v %+v", got[3], got[4], got[5])
	}

	closed(t, conn, served)
}

// closed closes the host's end and waits for Serve to end cleanly.
func closed(t *testing.T, conn net.Conn, served chan error) {
	t.Helper()

	_ = conn.Close() //nolint:errcheck // closing is the point

	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("serve ended with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve didn't end when the host closed")
	}
}

// A call the host gives up on while it waits for host answers ends
// without answering, and Serve ends cleanly when the host closes.
func TestServeDropsACancelledCall(t *testing.T) {
	conn, enc, sc, served := hostEnd(t, func(string, []byte) ([]byte, error) {
		return []byte(`{"host":[{"call":"state.get","key":"k"}]}`), nil
	})

	if err := enc.Encode(prx.Frame{Type: prx.FrameCall, ID: 1, Call: "ui", In: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}

	if f := next(t, sc); len(f.Host) == 0 {
		t.Fatalf("no host ask: %+v", f)
	}

	if err := enc.Encode(prx.Frame{Type: prx.FrameCancel, ID: 1}); err != nil {
		t.Fatal(err)
	}

	if err := enc.Encode(prx.Frame{Type: prx.FrameCall, ID: 2, Call: "ui", In: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}

	if f := next(t, sc); f.ID != 2 {
		t.Fatalf("the cancelled call answered: %+v", f)
	}

	closed(t, conn, served)
}

// A frame of a type the plugin doesn't know is refused, by its id, and the
// connection serves on: a host newer than the plugin breaks nothing.
func TestServeRefusesAFrameOfUnknownType(t *testing.T) {
	conn, enc, sc, served := hostEnd(t, func(string, []byte) ([]byte, error) { return []byte(`{"ok":true}`), nil })

	if err := enc.Encode(map[string]any{"type": "notify", "id": 4, "page": "p"}); err != nil {
		t.Fatal(err)
	}

	if f := next(t, sc); f.Type != prx.FrameRefused || f.ID != 4 || !strings.Contains(f.Error, `"notify"`) {
		t.Fatalf("the unknown frame: %+v", f)
	}

	if err := enc.Encode(prx.Frame{Type: prx.FrameCall, ID: 5, Call: "ui", In: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}

	if f := next(t, sc); f.Type != prx.FrameOut || f.ID != 5 {
		t.Fatalf("the call after it: %+v", f)
	}

	closed(t, conn, served)
}

// A handler that asks in two rounds gets both rounds' answers in the
// third: each round adds to the answers of the rounds before.
func TestServeKeepsEveryRoundsAnswers(t *testing.T) {
	conn, enc, sc, served := hostEnd(t, func(_ string, in []byte) ([]byte, error) {
		var req struct {
			HostAnswers []prx.HostAnswer `json:"host_answers"`
		}
		if err := json.Unmarshal(in, &req); err != nil {
			return nil, fmt.Errorf("the request: %w", err)
		}

		switch len(req.HostAnswers) {
		case 0:
			return []byte(`{"host":[{"call":"state.get","id":"a"}]}`), nil
		case 1:
			return []byte(`{"host":[{"call":"state.get","id":"b"}]}`), nil
		}

		out, err := json.Marshal(req.HostAnswers)

		return []byte(`{"got":` + string(out) + `}`), err
	})

	if err := enc.Encode(prx.Frame{Type: prx.FrameCall, ID: 1, Call: "route", In: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"a", "b"} {
		f := next(t, sc)
		if f.Type != prx.FrameHost || !strings.Contains(string(f.Host), `"id":"`+id+`"`) {
			t.Fatalf("round %s: %+v", id, f)
		}

		if err := enc.Encode(prx.Frame{Type: prx.FrameAnswers, ID: 1, HostAnswers: json.RawMessage(`[{"call":"state.get","id":"` + id + `","answer":"` + id + `"}]`)}); err != nil {
			t.Fatal(err)
		}
	}

	f := next(t, sc)
	if want := `{"got":[{"call":"state.get","id":"a","answer":"a"},{"call":"state.get","id":"b","answer":"b"}]}`; f.Type != prx.FrameOut || string(f.Out) != want {
		t.Errorf("the last round: %+v, want %s", f, want)
	}

	closed(t, conn, served)
}

// An ask without an id is named by what it asks, so one asked again in a
// later round is kept once.
func TestServeNamesAsksWithoutAnID(t *testing.T) {
	conn, enc, sc, served := hostEnd(t, func(_ string, in []byte) ([]byte, error) {
		var req struct {
			HostAnswers []prx.HostAnswer `json:"host_answers"`
		}
		if err := json.Unmarshal(in, &req); err != nil {
			return nil, fmt.Errorf("the request: %w", err)
		}

		switch len(req.HostAnswers) {
		case 0:
			return []byte(`{"host":[{"call":"state.get","key":"a"}]}`), nil
		case 1:
			return []byte(`{"host":[{"call":"state.get","key":"a"},{"call":"state.get","key":"b"}]}`), nil
		}

		return []byte(`{"answers":` + strconv.Itoa(len(req.HostAnswers)) + `}`), nil
	})

	if err := enc.Encode(prx.Frame{Type: prx.FrameCall, ID: 1, Call: "route", In: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		f := next(t, sc)

		var asks []prx.HostCall
		if err := json.Unmarshal(f.Host, &asks); err != nil || f.Type != prx.FrameHost {
			t.Fatalf("%v: %+v", err, f)
		}

		answers := make([]prx.HostAnswer, 0, len(asks))
		for _, a := range asks {
			if a.ID == "" {
				t.Fatalf("an ask without an id: %+v", a)
			}

			answers = append(answers, prx.HostAnswer{Call: a.Call, ID: a.ID, Answer: json.RawMessage(`"` + a.Key + `"`)})
		}

		raw, err := json.Marshal(answers)
		if err != nil {
			t.Fatal(err)
		}

		if err := enc.Encode(prx.Frame{Type: prx.FrameAnswers, ID: 1, HostAnswers: raw}); err != nil {
			t.Fatal(err)
		}
	}

	if f := next(t, sc); f.Type != prx.FrameOut || string(f.Out) != `{"answers":2}` {
		t.Errorf("the last round: %+v, want two answers kept", f)
	}

	closed(t, conn, served)
}
