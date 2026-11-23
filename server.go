package prx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sync"
	"time"
)

// The context keys: a component's own [Ctx], a session without one (a
// read, a server run), server code, and a render's server code.
type (
	ctxKey     struct{}
	sessionKey struct{}
	serverKey  struct{}
	renderKey  struct{}
)

// Deadline, Done, Err and Value make a component's Ctx a context.Context,
// the page's: a server function takes it as its first argument.
func (c *Ctx) Deadline() (time.Time, bool) { return c.p.s.ctx.Deadline() }

// Done is closed when the page closes.
func (c *Ctx) Done() <-chan struct{} { return c.p.s.ctx.Done() }

// Err says why the page's context ended.
func (c *Ctx) Err() error { return c.p.s.ctx.Err() } //nolint:wrapcheck // the page's own

// Value is the page context's value for key.
func (c *Ctx) Value(key any) any {
	if _, ok := key.(ctxKey); ok {
		return c
	}

	return c.p.s.ctx.Value(key)
}

// sessionOf is the page a context is of, and the component when it is a
// component's.
func sessionOf(ctx context.Context) (*session, *Ctx) {
	if ctx == nil {
		return nil, nil
	}

	if c, ok := ctx.Value(ctxKey{}).(*Ctx); ok && c.p != nil {
		return c.p.s, c
	}

	if s, ok := ctx.Value(sessionKey{}).(*session); ok {
		return s, nil
	}

	return nil, nil
}

// serverCode says whether a context is server code's: a UseServer body or
// a server function the build wrapped.
func serverCode(ctx context.Context) bool {
	if c, ok := ctx.(*Ctx); ok {
		return c.server
	}

	on, _ := ctx.Value(serverKey{}).(bool) //nolint:errcheck // false when unset

	return on
}

// serverContext is ctx as server code of s gets it.
func serverContext(ctx context.Context, s *session) context.Context {
	return context.WithValue(context.WithValue(ctx, sessionKey{}, s), serverKey{}, true)
}

// renders says whether ctx's code runs in a render, which only reads:
// a component's, or a server function's a render called.
func renders(ctx context.Context) bool {
	if on, _ := ctx.Value(renderKey{}).(bool); on { //nolint:errcheck // false when unset
		return true
	}

	_, c := sessionOf(ctx)

	return c != nil && !c.p.done && !serverCode(ctx)
}

// ServerOption sets how a server function runs.
type ServerOption func(*serverOpts)

type serverOpts struct{ requires string }

// Requires is the access a server function needs beyond the page's own:
// a role, a core permission, the extension's own or a contract's. The
// gateway checks it before the server runs it.
func Requires(access string) ServerOption { return func(o *serverOpts) { o.requires = access } }

// ServerFunc is a server function a component made with [UseServer]: call
// it, or hand it to an element ([OnClick], [OnSubmit]). It runs in the
// plugin's process alone, as the person viewing; in the browser a call
// goes there, and the page shows it pending meanwhile.
type ServerFunc struct {
	id       string
	requires string
	c        *Ctx
	fn       func(ctx context.Context) error
}

// UseServer runs fn in the plugin's server process alone: never in the
// browser, whose download holds a stub in its place.
//
// As a source, fn(ctx) may hold external connections ([UseDependency]) and
// sources of its own; what it sets reaches every page showing it as state.
// One run serves every open page of the process with the same page and
// props, and lives while one does.
//
// As a function, fn(ctx) error is what UseServer answers, to call or to
// hand to an element: it runs when called, its writes checked as the
// person viewing, after the gateway checked they hold what [Requires]
// names.
func UseServer[F func(context.Context) | func(context.Context) error](c *Ctx, fn F, opts ...ServerOption) ServerFunc {
	id := c.hook("server")

	var o serverOpts
	for _, opt := range opts {
		opt(&o)
	}

	switch f := any(fn).(type) {
	case func(context.Context):
		c.p.servers[id] = serverUse{c: c, fn: f}

		return ServerFunc{id: id, c: c}
	case func(context.Context) error:
		return ServerFunc{id: id, requires: o.requires, c: c, fn: f}
	}

	return ServerFunc{}
}

// needServer is a call of server code in the browser: the event that made
// it goes to the server, which runs it whole.
type needServer struct{ hook string }

// Call runs the function: on the server at once, its error what it
// answered; in the browser it goes to the server with the event that
// called it, once while it is on its way.
func (f ServerFunc) Call() error {
	if f.c == nil {
		misusef("a ServerFunc that UseServer didn't make")
	}

	if f.fn == nil {
		misusef("UseServer %s is a source: it runs, it isn't called", f.id)
	}

	return f.invoke(false)
}

// Pending says a call from the browser is on its way to the server.
func (f ServerFunc) Pending() bool {
	return f.c != nil && f.c.p.s.pendingHook(f.id)
}

// invoke runs the function; checked says the gateway checked what it
// requires for this event already.
func (f ServerFunc) invoke(checked bool) error {
	s := f.c.p.s

	if s.where == Browser {
		panic(needServer{hook: f.id})
	}

	if !checked {
		if err := s.require(f.requires); err != nil {
			return err
		}
	}

	was := f.c.server
	f.c.server = true

	defer func() { f.c.server = was }()

	err := f.fn(serverContext(s.ctx, s))
	if err == nil {
		s.wrote = true
	}

	return err
}

// HostRequire is the host call that asks the gateway whether the person
// viewing holds an access, before server code that requires it runs; the
// gateway records each answer.
const HostRequire = "page.require"

// RequireError is an access the person viewing doesn't hold.
type RequireError struct{ Access string }

func (r *RequireError) Error() string { return "your role doesn't allow this: it needs " + r.Access }

// require asks the gateway whether the caller holds access, once a page.
func (s *session) require(access string) error {
	if access == "" {
		return nil
	}

	s.cmu.Lock()
	ok := s.checked[access]
	s.cmu.Unlock()

	if ok {
		return nil
	}

	host := s.currentHost()
	if host == nil {
		return &RequireError{Access: access}
	}

	var held bool
	if err := host.Ask(HostCall{Call: HostRequire, Key: access}, &held); err != nil {
		return fmt.Errorf("prx: checking %s: %w", access, err)
	}

	if !held {
		return &RequireError{Access: access}
	}

	s.cmu.Lock()
	s.checked[access] = true
	s.cmu.Unlock()

	return nil
}

// funcName is a server function's name: as a read's, it starts with a
// letter and holds lower-case letters, digits and -.
var funcName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// serverEntry is a server function as the build registers it.
type serverEntry struct {
	requires string
	run      func(ctx context.Context, args []json.RawMessage) (any, error)
}

var (
	smu         sync.Mutex
	serverFuncs = map[string]serverEntry{}
	required    = map[string]bool{}
)

// RegisterServerFunc registers a server function by its name, for the
// browser to call. The plugin's build writes the calls; an extension
// doesn't.
func RegisterServerFunc(name, requires string, run func(ctx context.Context, args []json.RawMessage) (any, error)) {
	if !funcName.MatchString(name) {
		panic("prx: a server function's name is lower-case letters, digits and -, not " + name)
	}

	smu.Lock()
	defer smu.Unlock()

	if _, dup := serverFuncs[name]; dup {
		panic("prx: two server functions named " + name)
	}

	serverFuncs[name] = serverEntry{requires: requires, run: run}

	if requires != "" {
		required[requires] = true
	}
}

// RegisterRequires names what the extension's server functions require,
// for describe. The plugin's build writes the calls.
func RegisterRequires(access ...string) {
	smu.Lock()
	defer smu.Unlock()

	for _, a := range access {
		required[a] = true
	}
}

func serverFunc(name string) (serverEntry, bool) {
	smu.Lock()
	defer smu.Unlock()

	e, ok := serverFuncs[name]

	return e, ok
}

// Required is every access the extension's server functions require.
func Required() []string {
	smu.Lock()
	defer smu.Unlock()

	return slices.Sorted(maps.Keys(required))
}

// DecodeArgs reads a server function's arguments, as the browser sent
// them, into outs.
func DecodeArgs(args []json.RawMessage, outs ...any) error {
	if len(args) != len(outs) {
		return fmt.Errorf("%w: %d arguments for %d", errNoArg, len(args), len(outs))
	}

	for i, raw := range args {
		if err := json.Unmarshal(raw, outs[i]); err != nil {
			return fmt.Errorf("prx: argument %d: %w", i, err)
		}
	}

	return nil
}

// ServerError is a server function's failure, as both runtimes show it.
type ServerError struct {
	Func string
	Why  string
}

func (e *ServerError) Error() string { return e.Why }

// ServerCall is a server function's body as the build makes it: in the
// plugin's process it checks what the function requires, runs body, and
// keeps a render's answer for the browser; in the browser, where body is
// nil, it answers what the server kept, or asks for it and is pending
// meanwhile. Called from an event in the browser, the event goes to the
// server, which runs it whole.
func ServerCall[T any](ctx context.Context, name, requires string, args []any, body func(ctx context.Context) Future[T]) Future[T] {
	s, c := sessionOf(ctx)
	if s == nil {
		if body == nil {
			return Reject[T](&ServerError{Func: name, Why: "a server function called outside a page"})
		}

		return body(context.WithValue(ctx, serverKey{}, true))
	}

	raw := make([]json.RawMessage, 0, len(args))
	for _, a := range args {
		raw = append(raw, mustJSON(a))
	}

	id := DataID(name, raw)
	rendering := c != nil && !c.p.done && !serverCode(ctx)

	if rendering || s.where == Browser {
		if f, ok := kept[T](s, c, id, name); ok {
			return f
		}
	}

	if s.where == Browser {
		if !rendering {
			panic(needServer{})
		}

		c.p.needRaw(id, name, raw)
		c.waiting = true

		return Future[T]{pending: true}
	}

	if body == nil {
		return Reject[T](&ServerError{Func: name, Why: "the plugin's process has no body for " + name})
	}

	var f Future[T]
	if err := s.require(requires); err != nil {
		f = Reject[T](err)
	} else {
		sctx := serverContext(ctx, s)
		if rendering {
			sctx = context.WithValue(sctx, renderKey{}, true)
		}

		f = body(sctx)
	}

	if !rendering {
		return f
	}

	return keep(s, c, id, name, f)
}

// keep keeps a render's answer as JSON carries it, so the browser renders
// the same from it.
func keep[T any](s *session, c *Ctx, id, name string, f Future[T]) Future[T] {
	v, err := f.Await()

	switch {
	case errors.Is(err, ErrPending):
		return f
	case err != nil:
		s.dataErr[id] = err.Error()
	default:
		s.data[id] = mustJSON(v)
		delete(s.decoded, id)
	}

	c.p.usedData[id] = true

	got, _ := kept[T](s, c, id, name)

	return got
}

// kept is the answer a page holds for a server function's call.
func kept[T any](s *session, c *Ctx, id, name string) (Future[T], bool) {
	if raw, ok := s.data[id]; ok {
		if c != nil && !c.p.done {
			c.p.usedData[id] = true
		}

		if v, ok := s.decoded[id].(T); ok {
			return Resolve(v), true
		}

		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return Reject[T](&ServerError{Func: name, Why: err.Error()}), true
		}

		s.decoded[id] = v

		return Resolve(v), true
	}

	if why, ok := s.dataErr[id]; ok {
		if c != nil && !c.p.done {
			c.p.usedData[id] = true
		}

		return Reject[T](&ServerError{Func: name, Why: why}), true
	}

	return Future[T]{}, false
}

// hostRead is the read the browser's runtime makes for a host call its
// render lacks, when the plugin's server code runs there: in tests and a
// build that wasn't rewritten.
const hostRead = "ui.host"

// Transport is the host the context's server code calls piperun through,
// as the person viewing; writes says the calls write, which a render, and
// code that isn't server code, may not. It is piperun's client's, never an
// extension's.
func Transport(ctx context.Context, writes bool) Host { return ctxHost{ctx: ctx, writes: writes} }

type ctxHost struct {
	ctx    context.Context //nolint:containedctx // the call's own
	writes bool
}

func (h ctxHost) Ask(call HostCall, out any) error {
	s, c := sessionOf(h.ctx)
	if s == nil {
		return &HostError{Call: call.Call, Why: "server code outside a page"}
	}

	if h.writes && s.where == Server && (renders(h.ctx) || !serverCode(h.ctx)) {
		return &HostError{Call: call.Call, Why: "a render only reads: write from a UseServer function or a server function an event calls"}
	}

	rendering := c != nil && !c.p.done && !serverCode(h.ctx)

	// a render keeps what it read, so the browser renders the same from it,
	// and a callback in the browser answers from what the page holds
	raw := []json.RawMessage{mustJSON(call)}
	id := DataID(hostRead, raw)

	if rendering || s.where == Browser && !serverCode(h.ctx) {
		if held, err := s.held(c, rendering, id, call, out); held {
			return err
		}
	}

	if !rendering {
		return s.ask(call, out)
	}

	if s.where == Browser {
		c.p.needRaw(id, hostRead, raw)
		c.waiting = true

		return ErrPending
	}

	host := s.currentHost()
	if host == nil {
		host = noHost{}
	}

	var a json.RawMessage

	err := host.Ask(call, &a)
	if he, ok := errors.AsType[*HostError](err); ok {
		s.dataErr[id] = he.Why
		c.p.usedData[id] = true

		return he
	}

	if err != nil {
		return err
	}

	if len(a) == 0 {
		a = json.RawMessage("null")
	}

	s.data[id] = a
	c.p.usedData[id] = true

	return answerInto(call, HostAnswer{Call: call.Call, Answer: a}, out)
}

// held answers a host call from what the page holds, and says whether it
// could; a render marks the answer used.
func (s *session) held(c *Ctx, rendering bool, id string, call HostCall, out any) (bool, error) {
	a, ok := s.data[id]
	why, failed := s.dataErr[id]

	if !ok && !failed {
		return false, nil
	}

	if rendering {
		c.p.usedData[id] = true
	}

	if failed {
		return true, &HostError{Call: call.Call, Why: why}
	}

	return true, answerInto(call, HostAnswer{Call: call.Call, Answer: a}, out)
}

// ask makes a host call of server code; in the browser the event that
// called it goes to the server.
func (s *session) ask(call HostCall, out any) error {
	if s.where == Browser {
		panic(needServer{})
	}

	host := s.currentHost()
	if host == nil {
		host = noHost{}
	}

	return host.Ask(call, out)
}

// readHost answers the read the browser's runtime makes for a host call.
func readHost(q *Query) (json.RawMessage, string) {
	var call HostCall
	if err := q.Arg(0, &call); err != nil {
		return nil, err.Error()
	}

	var a json.RawMessage

	err := q.Host.Ask(call, &a)
	if he, ok := errors.AsType[*HostError](err); ok {
		return nil, he.Why
	}

	if err != nil {
		return nil, err.Error()
	}

	if len(a) == 0 {
		a = json.RawMessage("null")
	}

	return a, ""
}

// Functions are the server functions' names and what each requires.
func Functions() map[string]string {
	smu.Lock()
	defer smu.Unlock()

	out := make(map[string]string, len(serverFuncs))
	for n, e := range serverFuncs {
		out[n] = e.requires
	}

	return out
}
