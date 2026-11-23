package prx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sync"
)

// serverRun is one UseServer body running in the process, shared by the
// open pages with the same page, props and hook: what it sets reaches each.
type serverRun struct {
	key    string
	cancel context.CancelFunc
	done   chan struct{}

	mu    sync.Mutex
	subs  map[*sourceSub]struct{}
	cells map[string]json.RawMessage
	err   error
}

// sourceSub is one page's source call on a run: the cells it has yet to
// send.
type sourceSub struct {
	// host is the source call's, as the person viewing.
	host    Host
	mu      sync.Mutex
	pending map[string]json.RawMessage
	wake    chan struct{}
}

func (s *sourceSub) put(cells map[string]json.RawMessage) {
	s.mu.Lock()
	maps.Copy(s.pending, cells)
	s.mu.Unlock()

	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *sourceSub) take() map[string]json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := s.pending
	s.pending = map[string]json.RawMessage{}

	return out
}

func (r *serverRun) broadcast(name string, raw json.RawMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cells[name] = raw

	for s := range r.subs {
		s.put(map[string]json.RawMessage{name: raw})
	}
}

// host is the host of a page the run serves: their calls are one
// viewer's, as each process serves one. The gateway answers reads alone.
func (r *serverRun) host() Host {
	r.mu.Lock()
	defer r.mu.Unlock()

	for s := range r.subs {
		if s.host != nil {
			return s.host
		}
	}

	return nil
}

func (r *serverRun) end(err error) {
	r.mu.Lock()
	r.err = err
	r.mu.Unlock()

	close(r.done)
}

var errNoServer = errors.New("prx: the page has no such server run")

// Running is how many server runs the process has, for tests.
func (r *Runtime) Running() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.runs)
}

// source joins a page to a server run, starting it when none runs, and
// sends the page each change of its cells until the gateway ends the call.
func (r *Runtime) source(ctx context.Context, c Call, host Host) (Answer, error) {
	key := c.Page + "\x00" + string(mustJSON(c.Props)) + "\x00" + c.Server
	sub := &sourceSub{host: host, pending: map[string]json.RawMessage{}, wake: make(chan struct{}, 1)}

	run, err := r.join(c, key, sub) //nolint:contextcheck // a run outlives the call that starts it
	if err != nil {
		return Answer{}, err
	}

	defer r.leave(run, sub)

	for {
		select {
		case <-ctx.Done():
			return Answer{}, nil
		case <-run.done:
			if run.err != nil {
				return Answer{}, run.err
			}

			return Answer{}, nil
		case <-sub.wake:
			cells := sub.take()
			if len(cells) == 0 {
				continue
			}

			if err := host.Ask(HostCall{Call: HostCells, Body: mustJSON(cells)}, nil); err != nil {
				return Answer{}, fmt.Errorf("prx: the page's cells: %w", err)
			}
		}
	}
}

// join is the run for key, started for c when none runs.
func (r *Runtime) join(c Call, key string, sub *sourceSub) (*serverRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if run, ok := r.runs[key]; ok {
		select {
		case <-run.done:
		default:
			run.mu.Lock()

			run.subs[sub] = struct{}{}
			if len(run.cells) > 0 {
				sub.put(maps.Clone(run.cells))
			}
			run.mu.Unlock()

			return run, nil
		}
	}

	// the run outlives the call that started it, until its last page goes
	rctx, cancel := context.WithCancel(context.Background())

	s, err := r.session(rctx, c, nil)
	if err != nil {
		cancel()

		return nil, err
	}

	if _, err := s.render(); err != nil {
		cancel()

		return nil, err
	}

	use, ok := s.servers[c.Server]
	if !ok {
		cancel()

		return nil, fmt.Errorf("%w: %s", errNoServer, c.Server)
	}

	run := &serverRun{key: key, cancel: cancel, done: make(chan struct{}), subs: map[*sourceSub]struct{}{sub: {}}, cells: map[string]json.RawMessage{}}
	s.onSet = run.broadcast
	s.hostFn = run.host
	use.c.server = true

	if r.runs == nil {
		r.runs = map[string]*serverRun{}
	}

	r.runs[key] = run

	go func() {
		var err error

		defer func() {
			if p := recover(); p != nil {
				err = recovered(p)
			}

			run.end(err)
		}()

		use.fn(serverContext(rctx, s))
	}()

	return run, nil
}

// leave takes a page off a run; the run ends with its last page.
func (r *Runtime) leave(run *serverRun, sub *sourceSub) {
	r.mu.Lock()
	defer r.mu.Unlock()

	run.mu.Lock()
	delete(run.subs, sub)
	last := len(run.subs) == 0
	run.mu.Unlock()

	if last {
		run.cancel()

		if r.runs[run.key] == run {
			delete(r.runs, run.key)
		}
	}
}
