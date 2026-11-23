package prx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// Where is where a page's components run: the plugin's server process,
// one call at a time, or the browser's worker, for as long as the page.
type Where int

// Where a page runs.
const (
	Server Where = iota
	Browser
)

// Env is what a page starts from: who opens it, in which language, the
// record it is about, and the call's time.
type Env struct {
	Caller Caller            `json:"caller"`
	Lang   string            `json:"lang,omitempty"`
	Props  map[string]string `json:"props,omitempty"`
	At     time.Time         `json:"at,omitzero"`
}

// Need is a read the browser's render lacks.
type Need struct {
	ID   string            `json:"id"`
	Read string            `json:"read"`
	Args []json.RawMessage `json:"args,omitempty"`
}

// session is one page's components and what they hold: its cells, the
// reads' answers, and the handlers, effects and server runs of its last
// render.
type session struct {
	page  PageDef
	where Where
	env   Env
	ctx   context.Context //nolint:containedctx // the page's own: it ends when the page closes
	host  Host
	deps  Dependencies
	// plain: server functions run unwrapped, as in a test of the source
	plain bool
	// hostFn is a server run's host: any page it serves now.
	hostFn func() Host

	// cmu guards the cells, which effects set from their own goroutines.
	cmu     sync.Mutex
	cells   map[string]json.RawMessage
	changed bool

	data    map[string]json.RawMessage
	decoded map[string]any
	dataErr map[string]string
	// last is each data hook's id last answered, shown stale meanwhile.
	last map[string]string
	// usedAt is when each answer came or a render last used it.
	usedAt map[string]time.Time

	kinds    map[string][]string
	tree     Node
	rendered bool
	owners   map[string]string
	// bound are the handlers of the last render's elements, by key and
	// action.
	bound    map[string]Handler
	handlers map[string][]func(Event) error
	acts     map[string]map[string]actUse
	effects  map[string]func(context.Context)
	servers  map[string]serverUse
	needs    []Need
	used     map[string]bool

	// pending are events on their way to the server, in the browser, with
	// the server functions each called; deferred, the deferred values to
	// catch up.
	pending  []sent
	deferred map[string]json.RawMessage
	running  map[string]context.CancelFunc

	// onSet hears every set of a server run's cells; dirty, a set outside
	// an event in the browser.
	onSet func(name string, raw json.RawMessage)
	dirty func()

	// checked are the accesses the gateway said the caller holds; wrote
	// says server code ran that may have written.
	checked map[string]bool
	wrote   bool
}

// sent is an event on its way to the server, and the server functions it
// called.
type sent struct {
	in    Input
	hooks []string
}

// currentHost is the host server code calls through now.
func (s *session) currentHost() Host {
	if s.hostFn != nil {
		return s.hostFn()
	}

	return s.host
}

func newSession(ctx context.Context, page PageDef, where Where, env Env) *session {
	return &session{
		page: page, where: where, env: env, ctx: ctx,
		cells: map[string]json.RawMessage{}, data: map[string]json.RawMessage{}, decoded: map[string]any{},
		dataErr: map[string]string{}, last: map[string]string{}, usedAt: map[string]time.Time{}, kinds: map[string][]string{},
		deferred: map[string]json.RawMessage{}, running: map[string]context.CancelFunc{}, checked: map[string]bool{},
	}
}

func (s *session) cell(name string) (json.RawMessage, bool) {
	s.cmu.Lock()
	defer s.cmu.Unlock()

	raw, ok := s.cells[name]

	return raw, ok
}

// setCell keeps a cell's value; a set (not a hook's first value) tells
// whoever listens.
func (s *session) setCell(name string, raw json.RawMessage, set bool) {
	s.cmu.Lock()
	old, had := s.cells[name]
	s.cells[name] = raw
	moved := !had || string(old) != string(raw)
	s.changed = s.changed || moved
	onSet, dirty := s.onSet, s.dirty
	s.cmu.Unlock()

	if set && moved && onSet != nil {
		onSet(name, raw)
	}

	if set && moved && dirty != nil {
		dirty()
	}
}

// Cells are the page's cells now.
func (s *session) Cells() map[string]json.RawMessage {
	s.cmu.Lock()
	defer s.cmu.Unlock()

	return maps.Clone(s.cells)
}

func (s *session) loadCells(cs map[string]json.RawMessage) {
	s.cmu.Lock()
	defer s.cmu.Unlock()

	maps.Copy(s.cells, cs)
}

func (s *session) loadData(data map[string]json.RawMessage, errs map[string]string) {
	maps.Copy(s.data, data)
	maps.Copy(s.dataErr, errs)

	now := time.Now()

	for id := range data {
		delete(s.decoded, id)
		s.usedAt[id] = now
	}

	for id := range errs {
		s.usedAt[id] = now
	}
}

// reopen starts the page's state anew at new props, as a page opened
// there; the answers it holds stay.
func (s *session) reopen(props map[string]string) {
	s.env.Props = maps.Clone(props)

	s.cmu.Lock()
	s.cells = map[string]json.RawMessage{}
	s.cmu.Unlock()

	clear(s.deferred)
	clear(s.last)
}

// The browser keeps up to heldAnswers answers its last render didn't use,
// another tab's say, so going back to one reads nothing; each for heldFor
// at most, so a hidden tab's answer is read again as the page's own are.
const (
	heldAnswers = 256
	heldFor     = 4 * time.Minute
)

// forget drops the answers a render didn't use: on the server all of
// them, in the browser those kept too long or past heldAnswers, the least
// lately used first, and a failed read kept too long, to try again.
func (s *session) forget(used map[string]bool) {
	var unused []string

	old := time.Now().Add(-heldFor)

	for id := range s.data {
		if !used[id] {
			unused = append(unused, id)
		}
	}

	if s.where == Browser {
		for id := range s.dataErr {
			if !used[id] && s.usedAt[id].Before(old) {
				delete(s.dataErr, id)
				delete(s.usedAt, id)
			}
		}

		slices.SortFunc(unused, func(a, b string) int { return s.usedAt[a].Compare(s.usedAt[b]) })

		stale := 0
		for stale < len(unused) && s.usedAt[unused[stale]].Before(old) {
			stale++
		}

		unused = unused[:max(stale, len(unused)-heldAnswers)]
	}

	for _, id := range unused {
		delete(s.data, id)
		delete(s.decoded, id)
		delete(s.usedAt, id)
	}
}

// forgetUnused drops every answer the last render didn't show: a write
// may have changed them.
func (s *session) forgetUnused() {
	keep := maps.Clone(s.used)
	if keep == nil {
		keep = map[string]bool{}
	}

	for _, id := range s.last {
		keep[id] = true
	}

	for id := range s.data {
		if !keep[id] {
			delete(s.data, id)
			delete(s.decoded, id)
			delete(s.usedAt, id)
		}
	}
}

func (s *session) pendingOf(action string) bool {
	return slices.ContainsFunc(s.pending, func(e sent) bool { return e.in.Action == action })
}

// pendingHook says a call of a server function is on its way.
func (s *session) pendingHook(hook string) bool {
	return slices.ContainsFunc(s.pending, func(e sent) bool { return slices.Contains(e.hooks, hook) })
}

func (s *session) inFlight() []Input {
	out := make([]Input, 0, len(s.pending))
	for _, e := range s.pending {
		out = append(out, e.in)
	}

	return out
}

func (s *session) defer_(id string, now json.RawMessage) { s.deferred[id] = now } //nolint:revive // defer is Go's

// read reads on the server, keeping the answer as the browser would get
// it: what JSON carries, so both render the same.
func (s *session) read(id string, args []any, fn func(q *Query) (any, error)) error {
	q := &Query{Host: s.host, Caller: s.env.Caller, Lang: s.env.Lang, Props: s.env.Props, At: s.env.At, Ctx: s.ctx}
	for _, a := range args {
		q.Args = append(q.Args, mustJSON(a))
	}

	if q.Host == nil {
		q.Host = noHost{}
	}

	v, err := fn(q)
	if err != nil {
		s.dataErr[id] = err.Error()

		return err
	}

	s.data[id] = mustJSON(v)

	return nil
}

// noHost refuses every host call: a render with no host to read through.
type noHost struct{}

func (noHost) Ask(c HostCall, _ any) error {
	return &HostError{Call: c.Call, Why: "this render has no host"}
}

// pass is one render: what its hooks met.
type pass struct {
	s        *session
	done     bool
	kinds    map[string][]string
	touched  map[string]bool
	handlers map[string][]func(Event) error
	acts     map[string]map[string]actUse
	effects  map[string]func(context.Context)
	servers  map[string]serverUse
	usedData map[string]bool
	needs    []Need
	waiting  map[string]bool
}

func newPass(s *session) *pass {
	return &pass{
		s: s, kinds: map[string][]string{}, touched: map[string]bool{}, handlers: map[string][]func(Event) error{},
		acts: map[string]map[string]actUse{}, effects: map[string]func(context.Context){}, servers: map[string]serverUse{},
		usedData: map[string]bool{}, waiting: map[string]bool{},
	}
}

func (p *pass) touch(id string) { p.touched[id] = true }

func (p *pass) need(id, read string, args []any) {
	raw := make([]json.RawMessage, 0, len(args))
	for _, a := range args {
		raw = append(raw, mustJSON(a))
	}

	p.needRaw(id, read, raw)
}

func (p *pass) needRaw(id, read string, args []json.RawMessage) {
	if slices.ContainsFunc(p.needs, func(n Need) bool { return n.ID == id }) {
		return
	}

	if len(args) == 0 {
		args = nil
	}

	p.needs = append(p.needs, Need{ID: id, Read: read, Args: args})
}

var (
	errHooks  = errors.New("prx: a component's hooks changed between renders")
	errFailed = errors.New("prx: a component failed")
)

// render renders the page from its cells and data and keeps the tree.
func (s *session) render() (Node, error) {
	p := newPass(s)

	n, err := p.run()
	if err != nil {
		return Node{}, err
	}

	for k, kinds := range p.kinds {
		if old, ok := s.kinds[k]; ok && !slices.Equal(old, kinds) {
			return Node{}, fmt.Errorf("%w: %s used %s, now %s", errHooks, k, strings.Join(old, ", "), strings.Join(kinds, ", "))
		}
	}

	owners, err := finish(&n)
	if err != nil {
		return Node{}, err
	}

	s.kinds = p.kinds

	// A component that went takes its cells with it.
	s.cmu.Lock()
	for name := range s.cells {
		if !p.touched[name] {
			delete(s.cells, name)
		}
	}
	s.cmu.Unlock()

	s.tree, s.rendered, s.owners = n, true, owners
	s.bound = map[string]Handler{}
	bind(&n, s.bound)
	s.handlers, s.acts, s.effects, s.servers = p.handlers, p.acts, p.effects, p.servers
	s.needs, s.used = p.needs, p.usedData

	keep := maps.Clone(p.usedData)
	for _, id := range s.last {
		keep[id] = true
	}

	now := time.Now()
	for id := range keep {
		s.usedAt[id] = now
	}

	s.forget(keep)

	return n, nil
}

func (p *pass) run() (n Node, err error) {
	defer func() {
		p.done = true

		if r := recover(); r != nil {
			err = recovered(r)
		}
	}()

	root := &Ctx{p: p, key: rootKey}
	n = p.s.page.Comp(root)

	return n, nil
}

// recovered is the error a panic in a component's code makes.
func recovered(r any) error {
	if m, ok := r.(*MisuseError); ok {
		return m
	}

	if err, ok := r.(error); ok {
		return fmt.Errorf("%w: %w", errFailed, err)
	}

	return fmt.Errorf("%w: %v", errFailed, r)
}

// ownerOf is the component whose element sent key: the innermost mounted
// one around it, else the page's own.
func (s *session) ownerOf(key string) string {
	best, comp := "", rootKey

	for k, c := range s.owners {
		if under(key, k) && len(k) > len(best) {
			best, comp = k, c
		}
	}

	return comp
}

// parentOf is the component around a component, "" for the page's own.
func parentOf(comp string) string {
	before, _, ok := strings.CutLast(comp, "/")
	if !ok {
		return ""
	}

	return before
}

// bind keeps the handlers of a tree's elements by their keys and actions.
func bind(n *Node, into map[string]Handler) {
	if n.on != nil {
		into[boundKey(n.Key, n.Props.On)] = *n.on
	}

	if n.sel != nil {
		into[boundKey(n.Key, n.Props.Select)] = *n.sel
	}

	for i := range n.Children {
		bind(&n.Children[i], into)
	}
}

func boundKey(key, action string) string { return key + " " + action }

// writing finds the writing action an event's component, or one around
// it, handles.
func (s *session) writing(e Event) (actUse, bool) {
	for k := s.ownerOf(e.Key); k != ""; k = parentOf(k) {
		if a, ok := s.acts[k][e.Action]; ok {
			return a, true
		}
	}

	return actUse{}, false
}

// outcome is what an event did.
type outcome struct {
	// problem is the words a refusal or failure shows; the state is as it was.
	problem *Value
	// toServer is a writing event the browser sends the server.
	toServer bool
	// wrote is a writing action that ran.
	wrote bool
	// restore puts the cells back as they were: the event went elsewhere.
	restore bool
	// hooks are the server functions the event called on its way.
	hooks []string
}

// event applies an event to the page: the handler of the element that
// sent it, or, for an action by its name, the component's.
func (s *session) event(e Input) (out outcome, err error) {
	if !s.rendered {
		if _, err := s.render(); err != nil {
			return outcome{}, err
		}
	}

	before := s.Cells()

	defer func() { out, err = s.after(e, before, out, err, recover()) }()

	if h, ok := s.bound[boundKey(e.Key, e.Action)]; ok && h.named == "" {
		return s.handle(h, e), nil
	}

	return s.named(e), nil
}

// after ends an event: server code a closure called in the browser sends
// the event there whole, and an event that failed, was refused or went
// elsewhere leaves the cells as they were.
func (s *session) after(e Input, before map[string]json.RawMessage, out outcome, err error, r any) (outcome, error) {
	if r != nil {
		if ns, ok := r.(needServer); ok && s.where == Browser {
			out, err = outcome{toServer: true, restore: true}, nil
			if ns.hook != "" {
				out.hooks = []string{ns.hook}
			}
		} else {
			err = recovered(r)
		}
	}

	if err != nil || out.problem != nil || out.restore {
		s.cmu.Lock()
		s.cells = before
		s.cmu.Unlock()
	}

	if err == nil && out.toServer {
		s.pending = append(s.pending, sent{in: e, hooks: out.hooks})
	}

	return out, err
}

// named applies an action by its name: a writing action's handler on the
// server (in the browser, it goes there), else the handlers of the
// innermost component that has some.
func (s *session) named(e Input) outcome {
	if a, ok := s.writing(e); ok {
		return s.write(a, e)
	}

	// an action the page declares needs an access the gateway checks: the
	// browser sends it there rather than handle it
	if s.where == Browser && slices.ContainsFunc(s.page.Actions, func(a *ActionDef) bool { return a.Name == e.Action }) {
		return outcome{toServer: true, restore: true}
	}

	for k := s.ownerOf(e.Key); k != ""; k = parentOf(k) {
		hs := s.handlers[k]
		if len(hs) == 0 {
			continue
		}

		for _, h := range hs {
			err := h(e)

			// a handler that reads what the browser hasn't got yet runs on
			// the server, which reads at once
			if errors.Is(err, ErrPending) && s.where == Browser {
				return outcome{toServer: true, restore: true}
			}

			if err != nil {
				return outcome{problem: problemOf(err)}
			}
		}

		break
	}

	return outcome{}
}

// handle runs an element's handler: a closure where the page runs, a
// server function on the server, where the browser sends it.
func (s *session) handle(h Handler, e Input) outcome {
	if h.srv != nil {
		return s.callBound(*h.srv)
	}

	err := h.run(e)

	// a closure that reads what the browser hasn't got yet runs on the
	// server, which reads at once
	if errors.Is(err, ErrPending) && s.where == Browser {
		return outcome{toServer: true, restore: true}
	}

	if err != nil {
		return outcome{problem: problemOf(err)}
	}

	return s.afterServer(outcome{})
}

// callBound runs the server function an element is bound to.
func (s *session) callBound(f ServerFunc) outcome {
	if f.fn == nil {
		misusef("UseServer %s is a source: an element can't call it", f.id)
	}

	if s.where == Browser {
		if f.Pending() {
			return outcome{}
		}

		return outcome{toServer: true, hooks: []string{f.id}}
	}

	// the gateway checked what it requires against the element
	if err := f.invoke(true); err != nil {
		return outcome{problem: problemOf(err)}
	}

	return s.afterServer(outcome{})
}

// afterServer reads anew what was read before server code wrote.
func (s *session) afterServer(o outcome) outcome {
	if s.wrote {
		s.wrote = false
		s.data, s.decoded, s.dataErr = map[string]json.RawMessage{}, map[string]any{}, map[string]string{}
		o.wrote = true
	}

	return o
}

// write runs a writing action on the server; in the browser it goes there,
// once while it is on its way.
func (s *session) write(a actUse, e Event) outcome {
	if s.where == Browser {
		if s.pendingOf(e.Action) {
			return outcome{}
		}

		return outcome{toServer: true}
	}

	host := s.host
	if host == nil {
		host = noHost{}
	}

	if err := a.fn(host, e); err != nil {
		return outcome{problem: problemOf(err)}
	}

	// what was read before a write is read anew
	s.data, s.decoded, s.dataErr = map[string]json.RawMessage{}, map[string]any{}, map[string]string{}

	return outcome{wrote: true}
}

// settle ends a writing event the server answered.
func (s *session) settle(action string) {
	if i := slices.IndexFunc(s.pending, func(e sent) bool { return e.in.Action == action }); i >= 0 {
		s.pending = slices.Delete(s.pending, i, i+1)
	}
}

// Refuse is an error for a handler to answer when it won't apply an
// event: the person sees text, in their language, and the state stays as
// it was.
func Refuse(text Value) error { return refusal{text: text} }

type refusal struct{ text Value }

func (r refusal) Error() string {
	if r.text.Key != "" {
		return r.text.Key
	}

	return fmt.Sprint(r.text.Plain)
}

// problemOf is the words an error from a handler shows.
func problemOf(err error) *Value {
	if r, ok := errors.AsType[refusal](err); ok {
		return new(r.text)
	}

	return new(Plain(err.Error()))
}

// rootKey is the key of a tree's root without one of its own, and of the
// page's own component.
const rootKey = "root"
