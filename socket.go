//go:build !(js && wasm)

package prx

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
)

// Frame is one line on an extension's socket: a JSON object and a newline,
// of a Type. The host starts a call (FrameCall, with Call and In) or a
// notify (FrameNotify: an event for an open page's effect, with In),
// answers the host calls the plugin asks for (FrameHost, with Host) with
// FrameAnswers, and may give up on a call (FrameCancel); the plugin ends
// each with FrameOut (Out) or FrameError (Error, and Exit: 1 failed, 3
// can't tell). ID ties a call's frames together, so one process serves
// many calls at once. A frame of a type either end doesn't know is
// answered with FrameRefused, and the connection carries on.
type Frame struct {
	Type        string          `json:"type"`
	ID          uint64          `json:"id"`
	Call        string          `json:"call,omitempty"`
	In          json.RawMessage `json:"in,omitempty"`
	Host        json.RawMessage `json:"host,omitempty"`
	HostAnswers json.RawMessage `json:"host_answers,omitempty"`
	Out         json.RawMessage `json:"out,omitempty"`
	Error       string          `json:"error,omitempty"`
	Exit        int             `json:"exit,omitempty"`
}

// The frames' types.
const (
	FrameCall    = "call"
	FrameNotify  = "notify"
	FrameAnswers = "answers"
	FrameCancel  = "cancel"
	FrameHost    = "host"
	FrameOut     = "out"
	FrameError   = "error"
	FrameRefused = "refused"
)

// ErrCantTell is a handler's answer that it can't tell: exit code 3.
var ErrCantTell = errors.New("can't tell")

// Live answers calls whose host calls are made as they come, each waiting
// for its answer: an app's [Runtime] is one.
type Live interface {
	Serves(call string) bool
	Handle(ctx context.Context, call string, in []byte, host Host) ([]byte, error)
}

// Serve answers the calls the host sends on the socket at sock, which
// the host listens on, until it closes the connection: each call in a
// goroutine of its own, so the handler must keep nothing between calls.
// The host calls an answer asks for go over the same connection, and the
// handler runs again in this process with their answers.
func Serve(sock string, handle CallHandler) error { return ServeLive(sock, handle, nil) }

// ServeLive serves as Serve does, live's calls (and every notify) through
// live.
func ServeLive(sock string, handle CallHandler, live Live) error {
	var d net.Dialer

	conn, err := d.DialContext(context.Background(), "unix", sock)
	if err != nil {
		return fmt.Errorf("prx: serve: %w", err)
	}

	return serveConn(conn, handle, live)
}

func serveConn(conn net.Conn, handle CallHandler, live Live) error {
	defer conn.Close() //nolint:errcheck // the host went away

	s := &server{enc: json.NewEncoder(conn), calls: map[uint64]*callState{}}
	dec := json.NewDecoder(bufio.NewReaderSize(conn, 64<<10))

	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		var f Frame
		if err := dec.Decode(&f); err != nil {
			s.endAll()

			return nil
		}

		switch f.Type {
		case FrameCall, FrameNotify:
			if f.Type == FrameNotify {
				f.Call = CallNotify
			}

			ctx, cancel := context.WithCancel(context.Background())
			cs := &callState{ch: make(chan Frame, 1), cancel: cancel}

			if !s.open(f.ID, cs) {
				cancel()
				s.send(Frame{Type: FrameRefused, ID: f.ID, Error: "a call with this id is under way"})

				continue
			}

			switch {
			case live != nil && live.Serves(f.Call):
				wg.Go(func() { s.serveLive(ctx, f, cs, live) })
			case f.Type == FrameNotify || handle == nil:
				cancel()
				s.close(f.ID)
				s.send(Frame{Type: FrameRefused, ID: f.ID, Error: fmt.Sprintf("no call %q here", f.Call)})
			default:
				wg.Go(func() { s.serve(f, cs, handle) })
			}
		case FrameAnswers, FrameCancel:
			s.deliver(f)
		default:
			s.send(Frame{Type: FrameRefused, ID: f.ID, Error: fmt.Sprintf("unknown frame type %q", f.Type)})
		}
	}
}

// callState is one call under way: its host answers come on ch, and a
// cancel ends its context.
type callState struct {
	ch     chan Frame
	cancel context.CancelFunc
}

// server is one connection's calls under way.
type server struct {
	wmu sync.Mutex
	enc *json.Encoder

	mu    sync.Mutex
	calls map[uint64]*callState
}

func (s *server) open(id uint64, cs *callState) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.calls[id]; ok {
		return false
	}

	s.calls[id] = cs

	return true
}

func (s *server) close(id uint64) {
	s.mu.Lock()
	cs, ok := s.calls[id]
	delete(s.calls, id)
	s.mu.Unlock()

	if ok {
		cs.cancel()
	}
}

// deliver hands a call its host answers or its cancel; a full channel is
// a host sending out of turn, and the frame is dropped.
func (s *server) deliver(f Frame) {
	s.mu.Lock()
	cs, ok := s.calls[f.ID]
	s.mu.Unlock()

	if !ok {
		return
	}

	if f.Type == FrameCancel {
		cs.cancel()
	}

	select {
	case cs.ch <- f:
	default:
	}
}

// endAll ends the calls waiting for answers that won't come.
func (s *server) endAll() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, cs := range s.calls {
		cs.cancel()

		select {
		case cs.ch <- Frame{Type: FrameCancel, ID: id}:
		default:
		}
	}
}

func (s *server) send(f Frame) {
	s.wmu.Lock()
	defer s.wmu.Unlock()

	_ = s.enc.Encode(f) //nolint:errcheck,errchkjson // a host gone reads nothing
}

// end sends a call's last frame.
func (s *server) end(id uint64, out []byte, err error) {
	switch {
	case errors.Is(err, errCancelled):
	case errors.Is(err, ErrCantTell):
		s.send(Frame{Type: FrameError, ID: id, Error: err.Error(), Exit: 3})
	case err != nil:
		s.send(Frame{Type: FrameError, ID: id, Error: err.Error(), Exit: 1})
	default:
		s.send(Frame{Type: FrameOut, ID: id, Out: out})
	}
}

// serve runs one call's rounds and sends its end.
func (s *server) serve(f Frame, cs *callState, handle CallHandler) {
	defer s.close(f.ID)

	out, err := rounds(f, cs.ch, handle, s.send)
	s.end(f.ID, out, err)
}

// serveLive runs one of live's calls, its host calls made over the
// connection as they come.
func (s *server) serveLive(ctx context.Context, f Frame, cs *callState, live Live) {
	defer s.close(f.ID)

	h := &sockHost{s: s, id: f.ID, ch: cs.ch, ctx: ctx}

	out, err := func() (out []byte, err error) {
		defer func() {
			if r := recover(); r != nil {
				out, err = nil, fmt.Errorf("%w: %s: %v", errPanicked, f.Call, r)
			}
		}()

		return live.Handle(ctx, f.Call, f.In, h)
	}()

	if ctx.Err() != nil && err == nil {
		// a call the host ended, such as a page's server run, ends quietly
		err = errCancelled
	}

	s.end(f.ID, out, err)
}

// sockHost makes a live call's host calls one at a time over the
// connection.
type sockHost struct {
	s   *server
	id  uint64
	ch  chan Frame
	ctx context.Context //nolint:containedctx // the call's own
}

func (h *sockHost) Ask(c HostCall, out any) error {
	c.ID = idOf(c)

	raw, err := json.Marshal([]HostCall{c})
	if err != nil {
		return fmt.Errorf("prx: %w", err)
	}

	h.s.send(Frame{Type: FrameHost, ID: h.id, Host: raw})

	select {
	case <-h.ctx.Done():
		return errCancelled
	case a := <-h.ch:
		if a.Type == FrameCancel {
			return errCancelled
		}

		var answers []HostAnswer
		if err := json.Unmarshal(a.HostAnswers, &answers); err != nil || len(answers) != 1 {
			return fmt.Errorf("%w: %s", errAnswers, c.Call)
		}

		return answerInto(c, answers[0], out)
	}
}

// maxRounds bounds the rounds of host calls of one call, as the host does.
const maxRounds = 8

var (
	errRounds    = fmt.Errorf("prx: still asking for host calls after %d rounds", maxRounds)
	errCancelled = errors.New("prx: the host gave up on the call")
	errPanicked  = errors.New("prx: the call panicked")
	errNotJSON   = errors.New("prx: the answer isn't JSON")
	errAnswers   = errors.New("prx: the host's answers don't read")
)

func rounds(f Frame, ch chan Frame, handle CallHandler, send func(Frame)) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("%w: %s: %v", errPanicked, f.Call, r)
		}
	}()

	in := []byte(f.In)

	for round := 0; ; round++ {
		got, err := handle(f.Call, in)
		if err != nil {
			return nil, err
		}

		if !json.Valid(got) {
			return nil, fmt.Errorf("%w: %s", errNotJSON, f.Call)
		}

		var asks struct {
			Host []json.RawMessage `json:"host"`
		}

		_ = json.Unmarshal(got, &asks) //nolint:errcheck // an answer of another shape asks for nothing

		if len(asks.Host) == 0 {
			return got, nil
		}

		if round == maxRounds {
			return nil, errRounds
		}

		host, err := namedAsks(asks.Host)
		if err != nil {
			return nil, err
		}

		send(Frame{Type: FrameHost, ID: f.ID, Host: host})

		a := <-ch
		if a.Type == FrameCancel {
			return nil, errCancelled
		}

		if in, err = withAnswers(in, a.HostAnswers); err != nil {
			return nil, err
		}
	}
}

// namedAsks are a round's host calls, each without an id given one made
// of what it asks: an ask repeated in a later round then has the same id,
// and its answer takes the place of the one kept.
func namedAsks(asks []json.RawMessage) (json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(asks))

	for _, raw := range asks {
		var ask map[string]json.RawMessage
		if err := json.Unmarshal(raw, &ask); err != nil {
			return nil, fmt.Errorf("%w: a host call isn't an object: %w", errNotJSON, err)
		}

		var id string

		_ = json.Unmarshal(ask["id"], &id) //nolint:errcheck // an id that isn't a string is none

		if id == "" {
			sum := sha256.Sum256(raw)
			ask["id"], _ = json.Marshal("r-" + hex.EncodeToString(sum[:8])) //nolint:errcheck,errchkjson // a string

			named, err := json.Marshal(ask)
			if err != nil {
				return nil, fmt.Errorf("prx: %w", err)
			}

			raw = named
		}

		out = append(out, raw)
	}

	host, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("prx: %w", err)
	}

	return host, nil
}

// withAnswers is the request again, with the host answers the host sent
// added to those of the rounds before: a handler of rounds sees every
// answer of its call so far, so one that asks in two rounds keeps the
// first round's. An answer for a call of the same name and id as one
// kept replaces it.
func withAnswers(in []byte, answers json.RawMessage) ([]byte, error) {
	obj := map[string]json.RawMessage{}
	if len(in) > 0 {
		if err := json.Unmarshal(in, &obj); err != nil {
			return nil, fmt.Errorf("prx: a request that isn't an object can't carry host answers: %w", err)
		}
	}

	var kept, added []json.RawMessage

	if raw, ok := obj["host_answers"]; ok {
		if err := json.Unmarshal(raw, &kept); err != nil {
			return nil, fmt.Errorf("%w: the request's host_answers: %w", errAnswers, err)
		}
	}

	if err := json.Unmarshal(answers, &added); err != nil {
		return nil, fmt.Errorf("%w: %w", errAnswers, err)
	}

	merged, err := json.Marshal(mergeAnswers(kept, added))
	if err != nil {
		return nil, fmt.Errorf("prx: %w", err)
	}

	obj["host_answers"] = merged

	out, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("prx: %w", err)
	}

	return out, nil
}

// mergeAnswers are kept with added after them, an added answer with an id
// taking the place of a kept one of the same call and id.
func mergeAnswers(kept, added []json.RawMessage) []json.RawMessage {
	type named struct {
		Call string `json:"call"`
		ID   string `json:"id"`
	}

	nameOf := func(raw json.RawMessage) named {
		var n named

		_ = json.Unmarshal(raw, &n) //nolint:errcheck // an answer of another shape has no name

		return n
	}

	n := len(kept)

	for _, a := range added {
		name := nameOf(a)

		i := -1
		if name.ID != "" {
			i = slices.IndexFunc(kept[:n], func(k json.RawMessage) bool { return nameOf(k) == name })
		}

		if i >= 0 {
			kept[i] = a
		} else {
			kept = append(kept, a)
		}
	}

	return kept
}
