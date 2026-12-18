package prx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sync"
	"time"
)

// The calls a plugin's runtime answers over its socket. A notify comes in
// a frame of its own type ([FrameNotify]).
const (
	CallUI     = "ui"
	CallRead   = "read"
	CallNotify = "notify"
	CallSource = "source"
	// HostCells is the host call a server run makes for each change of its
	// cells, on its source call.
	HostCells = "page.cells"
	// ReadShows is the read that asks a page whether it has anything to
	// show for its props ([PageDef.Shows]); it answers true or false.
	ReadShows = "ui.shows"
)

// CallHandler answers one call as a plugin's program does: its name and
// request in, its answer out. An answer of {"host": [...]} asks the host
// for host calls; the handler then runs again with the request and their
// answers in "host_answers".
type CallHandler func(call string, in []byte) ([]byte, error)

// Call is what the host sends a page's calls: the page, who opens it, in
// which language and about which record, the call's time, and the state
// and data the host keeps for the page. A ui call may carry an event
// to apply; a notify, the effect to run and the changes its watches saw;
// a source call, the server run to join; a read call, the read and its
// arguments.
type Call struct {
	Protocol   int                        `json:"protocol"`
	Page       string                     `json:"page"`
	Lang       string                     `json:"lang,omitempty"`
	Props      map[string]string          `json:"props,omitempty"`
	Caller     Caller                     `json:"caller"`
	At         time.Time                  `json:"at,omitzero"`
	State      map[string]json.RawMessage `json:"state,omitempty"`
	Data       map[string]json.RawMessage `json:"data,omitempty"`
	DataErrors map[string]string          `json:"data_errors,omitempty"`
	Event      *Input                     `json:"event,omitempty"`
	Effect     string                     `json:"effect,omitempty"`
	Changes    []Change                   `json:"changes,omitempty"`
	Server     string                     `json:"server,omitempty"`
	Read       string                     `json:"read,omitempty"`
	Args       []json.RawMessage          `json:"args,omitempty"`
}

// Answer is the plugin's: the state, the tree, the reads' answers it
// rendered from, the extension's words when the call rendered from
// scratch, and, when a handler refused the event, why. Effects and
// Servers name the page's effects and server runs, for the host to
// run; a notify's Watches are what its effect watches now. A read
// answers Value or Error.
type Answer struct {
	State      map[string]json.RawMessage `json:"state"`
	Tree       Node                       `json:"tree,omitzero"`
	Data       map[string]json.RawMessage `json:"data,omitempty"`
	DataErrors map[string]string          `json:"data_errors,omitempty"`
	Messages   map[string]any             `json:"messages,omitempty"`
	Problem    *Value                     `json:"problem,omitempty"`
	Effects    []string                   `json:"effects,omitempty"`
	Servers    []string                   `json:"servers,omitempty"`
	Watches    []Source                   `json:"watches,omitempty"`
	Value      json.RawMessage            `json:"value,omitempty"`
	Error      string                     `json:"error,omitempty"`
}

// Runtime answers an app's calls in the plugin's server process: renders
// and events, reads, effects and server runs. It keeps nothing of a page
// between calls but its server runs, shared by every page of the process.
type Runtime struct {
	App     Component
	Locales fs.FS
	Deps    Dependencies
	// PlainCalls says the server functions run as plain calls, as a test
	// runs the source no plugin build wrapped: what they ask of
	// UseDependency is served while the server renders.
	PlainCalls bool

	once  sync.Once
	pages []PageDef
	perr  error

	mu   sync.Mutex
	runs map[string]*serverRun
}

// Pages are the app's pages.
func (r *Runtime) Pages() ([]PageDef, error) {
	r.once.Do(func() { r.pages, r.perr = pagesOf(r.App) })

	return r.pages, r.perr
}

// Describe is what describe says of the app's pages, mounts and reads.
func (r *Runtime) Describe() (Described, error) {
	pages, err := r.Pages()
	if err != nil {
		return Described{}, err
	}

	return describe(pages), nil
}

// Messages are the extension's words in lang.
func (r *Runtime) Messages(lang string) (map[string]any, error) { return messages(r.Locales, lang) }

// Serves says whether call is one of the runtime's.
func (r *Runtime) Serves(call string) bool {
	return slices.Contains([]string{CallUI, CallRead, CallNotify, CallSource}, call)
}

// effectBudget bounds an effect's run on the server. A run that mounts the
// effect and waits on something other than its watches ends then; one
// with changes to take that hasn't ended fails, and its changes come
// again in the next.
const effectBudget = 10 * time.Second

// Handle answers one of the runtime's calls; host makes its host calls,
// as the caller.
func (r *Runtime) Handle(ctx context.Context, call string, in []byte, host Host) ([]byte, error) {
	var c Call
	if err := json.Unmarshal(in, &c); err != nil {
		return nil, fmt.Errorf("prx: the call: %w", err)
	}

	var (
		a   Answer
		err error
	)

	switch call {
	case CallUI:
		a, err = r.ui(ctx, c, host)
	case CallRead:
		a = r.read(ctx, c, host)
	case CallNotify:
		a, err = r.notify(ctx, c, host)
	case CallSource:
		a, err = r.source(ctx, c, host)
	default:
		return nil, fmt.Errorf("%w: no call %q", errCall, call)
	}

	if err != nil {
		return nil, err
	}

	out, err := json.Marshal(a)
	if err != nil {
		return nil, fmt.Errorf("prx: the answer: %w", err)
	}

	return out, nil
}

var (
	errCall       = errors.New("ui")
	errEffectTime = errors.New("prx: an effect ran past its time with changes to take; they come again")
)

// session is a server session for one call.
func (r *Runtime) session(ctx context.Context, c Call, host Host) (*session, error) {
	pages, err := r.Pages() //nolint:contextcheck // read once off the root, which reads nothing
	if err != nil {
		return nil, err
	}

	p, err := pageNamed(pages, c.Page)
	if err != nil {
		return nil, err
	}

	if err := p.CheckProps(c.Props); err != nil {
		return nil, err
	}

	s := newSession(ctx, p, Server, Env{Caller: c.Caller, Lang: c.Lang, Props: c.Props, At: c.At})
	s.host, s.deps, s.plain = host, r.Deps, r.PlainCalls
	s.loadCells(c.State)
	s.loadData(c.Data, c.DataErrors)

	return s, nil
}

// answer is a session's state, tree and what it rendered from.
func (s *session) answer(tree Node) Answer {
	a := Answer{State: s.Cells(), Tree: tree}

	for id := range s.used {
		if raw, ok := s.data[id]; ok {
			if a.Data == nil {
				a.Data = map[string]json.RawMessage{}
			}

			a.Data[id] = raw
		}

		if why, ok := s.dataErr[id]; ok {
			if a.DataErrors == nil {
				a.DataErrors = map[string]string{}
			}

			a.DataErrors[id] = why
		}
	}

	a.Effects = slices.Sorted(maps.Keys(s.effects))
	a.Servers = slices.Sorted(maps.Keys(s.servers))

	return a
}

func (r *Runtime) ui(ctx context.Context, c Call, host Host) (Answer, error) {
	s, err := r.session(ctx, c, host)
	if err != nil {
		return Answer{}, err
	}

	var problem *Value

	if c.Event != nil {
		if _, err := s.render(); err != nil {
			return Answer{}, err
		}

		out, err := s.event(*c.Event) //nolint:contextcheck // server code runs with the page's context
		if err != nil {
			return Answer{}, err
		}

		problem = out.problem
	}

	tree, err := s.render()
	if err != nil {
		return Answer{}, err
	}

	a := s.answer(tree)
	a.Problem = problem

	if c.State == nil && c.Event == nil {
		if a.Messages, err = r.Messages(c.Lang); err != nil {
			return Answer{}, err
		}
	}

	return a, nil
}

func (r *Runtime) read(ctx context.Context, c Call, host Host) Answer {
	if host == nil {
		host = noHost{}
	}

	if err := r.readProps(c); err != nil { //nolint:contextcheck // read once off the root, which reads nothing
		return Answer{Error: err.Error()}
	}

	q := &Query{Host: host, Caller: c.Caller, Lang: c.Lang, Props: c.Props, At: c.At, Args: c.Args, Ctx: ctx}

	if c.Read == hostRead {
		raw, why := readHost(q)

		return Answer{Value: raw, Error: why}
	}

	if c.Read == ReadShows {
		return r.shows(ctx, c, host)
	}

	if f, ok := serverFunc(c.Read); ok {
		return r.callServer(ctx, c, host, f)
	}

	e, ok := reads[c.Read]
	if !ok {
		return Answer{Error: "no read " + c.Read}
	}

	raw, err := e.run(q)
	if err != nil {
		return Answer{Error: err.Error()}
	}

	return Answer{Value: raw}
}

// readProps says whether a read's props are its page's: a read with
// props names a page that takes them.
func (r *Runtime) readProps(c Call) error {
	if len(c.Props) == 0 {
		return nil
	}

	pages, err := r.Pages()
	if err != nil {
		return err
	}

	p, err := pageNamed(pages, c.Page)
	if err != nil {
		return err
	}

	return p.CheckProps(c.Props)
}

// callServer runs a server function the browser's render asked for: the
// host checked the caller holds what it requires, as a read's access.
func (r *Runtime) callServer(ctx context.Context, c Call, host Host, f serverEntry) Answer {
	s := newSession(ctx, PageDef{Name: c.Page}, Server, Env{Caller: c.Caller, Lang: c.Lang, Props: c.Props, At: c.At})
	s.host, s.deps, s.plain = host, r.Deps, r.PlainCalls

	if f.requires != "" {
		s.checked[f.requires] = true
	}

	v, err := runServer(serverContext(ctx, s), f, c.Args)
	if err != nil {
		return Answer{Error: err.Error()}
	}

	raw, err := json.Marshal(v)
	if err != nil {
		return Answer{Error: err.Error()}
	}

	return Answer{Value: raw}
}

// shows answers whether a page has anything to show for its props: what
// its question says, or yes for a page that asks none.
func (r *Runtime) shows(ctx context.Context, c Call, host Host) Answer {
	pages, err := r.Pages() //nolint:contextcheck // read once off the root, which reads nothing
	if err != nil {
		return Answer{Error: err.Error()}
	}

	p, err := pageNamed(pages, c.Page)
	if err != nil {
		return Answer{Error: err.Error()}
	}

	if err := p.CheckProps(c.Props); err != nil {
		return Answer{Error: err.Error()}
	}

	yes := true

	if p.shows != nil {
		s := newSession(ctx, p, Server, Env{Caller: c.Caller, Lang: c.Lang, Props: c.Props, At: c.At})
		s.host, s.deps, s.plain = host, r.Deps, r.PlainCalls

		if yes, err = askShows(serverContext(ctx, s), p.shows, c.Props); err != nil {
			return Answer{Error: err.Error()}
		}
	}

	return Answer{Value: mustJSON(yes)}
}

// askShows asks a page's question, a panic in it an error.
func askShows(ctx context.Context, fn func(context.Context, map[string]string) Future[bool], props map[string]string) (yes bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = recovered(p)
		}
	}()

	if props == nil {
		props = map[string]string{}
	}

	return fn(ctx, props).Await()
}

// runServer runs a server function, a panic in it an error.
func runServer(ctx context.Context, f serverEntry, args []json.RawMessage) (v any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = recovered(p)
		}
	}()

	return f.run(ctx, args)
}

// notify runs one of the page's effects: when it mounts, or with the
// changes its watches saw.
func (r *Runtime) notify(ctx context.Context, c Call, host Host) (Answer, error) {
	s, err := r.session(ctx, c, host)
	if err != nil {
		return Answer{}, err
	}

	if _, err := s.render(); err != nil {
		return Answer{}, err
	}

	fn, ok := s.effects[c.Effect]
	if !ok {
		// the effect's component went: nothing to run, nothing to watch
		tree, err := s.render()

		return s.answer(tree), err
	}

	run := &effectRun{id: c.Effect, events: map[string][]Change{}}
	for _, ch := range c.Changes {
		run.events[ch.Source.ID()] = append(run.events[ch.Source.ID()], ch)
	}

	ectx, cancel := context.WithTimeout(context.WithValue(ctx, runKey{}, run), effectBudget)
	done := make(chan error, 1)

	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- recovered(p)
			}
		}()

		fn(ectx)

		done <- nil
	}()

	select {
	case err = <-done:
	case <-ectx.Done():
		if len(c.Changes) > 0 && ctx.Err() == nil {
			err = fmt.Errorf("%w: %s", errEffectTime, c.Effect)
		}
	}

	cancel()

	if err != nil {
		return Answer{}, err
	}

	tree, err := s.render()
	if err != nil {
		return Answer{}, err
	}

	a := s.answer(tree)
	a.Watches = run.watching()

	return a, nil
}
