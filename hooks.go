package prx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// Component is a part of a page: a function of its hooks that answers its
// tree. Hooks are named by the component's place and their order, so a
// component calls the same hooks in the same order on every render.
type Component func(c *Ctx) Node

// Ctx is one component's view of a render: the hooks it calls, the page's
// caller, language and props.
type Ctx struct {
	p   *pass
	key string
	n   int
	// server marks the context a UseServer body runs with.
	server bool
	// waiting marks a component whose data is on its way.
	waiting bool
}

// Caller is who has the page open.
func (c *Ctx) Caller() Caller { return c.p.s.env.Caller }

// Lang is the page's language.
func (c *Ctx) Lang() string { return c.p.s.env.Lang }

// Props are what the page's mount tells it about its record: those the
// page takes ([PageDef.Takes]), no other.
func (c *Ctx) Props() map[string]string { return c.p.s.env.Props }

// Prop is one of the page's props.
func (c *Ctx) Prop(name string) string { return c.p.s.env.Props[name] }

// At is the call's time: the same in every render of one call.
func (c *Ctx) At() time.Time { return c.p.s.env.At }

// InBrowser says whether the component runs in the browser's worker.
func (c *Ctx) InBrowser() bool { return c.p.s.where == Browser }

// Pending says an event of the page is on its way to the server, in the
// browser; a server function says whether it is ([ServerFunc.Pending]).
func (c *Ctx) Pending() bool { return len(c.p.s.pending) > 0 }

// MisuseError is a hook used where it can't be: a render that breaks the rules
// of hooks fails with it.
type MisuseError struct{ What string }

func (m *MisuseError) Error() string { return "prx: " + m.What }

func misusef(format string, args ...any) { panic(&MisuseError{What: fmt.Sprintf(format, args...)}) }

// hook names the next hook of the component and records its kind.
func (c *Ctx) hook(kind string) string {
	if c.p == nil || c.p.done {
		misusef("a %s hook outside its component's render", kind)
	}

	id := c.key + "." + strconv.Itoa(c.n)
	c.n++
	c.p.kinds[c.key] = append(c.p.kinds[c.key], kind)

	return id
}

// Mount renders a child component under key: its hooks are its own, and
// events from its elements go to its handlers first.
func Mount(c *Ctx, key string, child Component) Node {
	if !keyRE(key) {
		misusef("mount key %q: letters, digits, - and _", key)
	}

	kc := &Ctx{p: c.p, key: c.key + "/" + key}
	n := child(kc).Keyed(key)
	n.owner = kc.key
	n.waiting = n.waiting || kc.waiting

	if kc.waiting {
		c.p.waiting[kc.key] = true
	}

	return n
}

// State is a cell of a page's state: a hook's value that the host keeps
// between calls and the browser's worker keeps in memory. It formats
// itself, and an element given the state itself shows its value and
// follows it: a change patches that value alone.
type State[T any] struct {
	name string
	s    *session
	v    T
	raw  json.RawMessage
}

// UseState is the component's next cell, init until it is set.
func UseState[T any](c *Ctx, init T) *State[T] {
	id := c.hook("state")
	st := &State[T]{name: id, s: c.p.s}

	c.p.touch(id)

	if raw, ok := c.p.s.cell(id); ok && json.Unmarshal(raw, &st.v) == nil {
		st.raw = raw

		return st
	}

	st.v = init
	st.raw = mustJSON(init)
	c.p.s.setCell(id, st.raw, false)

	return st
}

// Get is the cell's value.
func (s *State[T]) Get() T {
	raw, ok := s.s.cell(s.name)
	if !ok || string(raw) == string(s.raw) {
		return s.v
	}

	var v T
	if json.Unmarshal(raw, &v) == nil {
		s.v, s.raw = v, raw
	}

	return s.v
}

// Set changes the cell's value.
func (s *State[T]) Set(v T) {
	s.v = v
	s.raw = mustJSON(v)
	s.s.setCell(s.name, s.raw, true)
}

// Update changes the cell's value by f.
func (s *State[T]) Update(f func(T) T) { s.Set(f(s.Get())) }

// Ref is a value an element shows that follows the cell.
func (s *State[T]) Ref() Value { return Value{Cell: s.name} }

// Name is the cell's name.
func (s *State[T]) Name() string { return s.name }

func (s *State[T]) words() Value { return s.Ref() }

// String is the cell's value as fmt prints it.
func (s *State[T]) String() string { return fmt.Sprint(s.Get()) }

// Format prints the cell's value, so the state formats as its value does.
func (s *State[T]) Format(f fmt.State, verb rune) {
	_, _ = fmt.Fprintf(f, fmt.FormatString(f, verb), s.Get())
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		misusef("a value that isn't JSON: %v", err)
	}

	return raw
}

// UseEffect runs fn where the component runs, once it is on the page, with
// a context that ends when the page closes or the component goes. On the
// server it runs when the page opens and again for each batch of events
// its watches deliver ([Watch]), ending with that run; in the browser it
// runs once and lives as long as the component.
func UseEffect(c *Ctx, fn func(ctx context.Context)) {
	id := c.hook("effect")
	c.p.effects[id] = fn
}

type serverUse struct {
	c  *Ctx
	fn func(ctx context.Context)
}

// Dependencies builds what UseDependency asks for, by type.
type Dependencies interface {
	Get(ctx context.Context, t reflect.Type) (any, error)
}

// UseDependency is the process's value of type T, built on first use: in
// server code alone, a UseServer body (given its component's Ctx) or a
// server function (given its context).
func UseDependency[T any](ctx context.Context) T {
	t := reflect.TypeFor[T]()

	s, _ := sessionOf(ctx)

	switch {
	case s == nil:
		misusef("UseDependency[%s] outside a page", t)
	case s.where == Browser || (!serverCode(ctx) && !s.plain):
		misusef("UseDependency[%s] outside a UseServer body or a server function", t)
	case s.deps == nil:
		misusef("UseDependency[%s]: nothing provides dependencies", t)
	}

	v, err := s.deps.Get(ctx, t)
	if err != nil {
		panic(fmt.Errorf("prx: dependency %s: %w", t, err))
	}

	out, ok := v.(T)
	if !ok {
		misusef("dependency %s is a %T", t, v)
	}

	return out
}

// OnEvent handles the events of the component's elements and, when they
// have no handler of their own, its children's. It runs where the
// component runs; an error keeps the state as it was and shows its words
// ([Refuse]).
//
// Deprecated: give each element a callback ([OnClick] and the others).
func OnEvent(c *Ctx, fn func(e Event) error) {
	c.hook("event")
	c.p.handlers[c.key] = append(c.p.handlers[c.key], fn)
}

// Input is an event as the wire carries it: the key of the element, its
// action, and a value (a table's new page, a tab's key) or a form's values
// by name. A page's handlers get what they need of it.
type Input struct {
	Key    string            `json:"key"`
	Action string            `json:"action"`
	Value  string            `json:"value,omitempty"`
	Values map[string]string `json:"values,omitempty"`
}

// Event is what the person did.
//
// Deprecated: a callback gets what it needs ([OnClick] and the others).
type Event = Input

// Bool is a form value as a checkbox sends it.
func (e Input) Bool(name string) bool { return e.Values[name] == "true" }

// Caller is who has the page open: a name and a role, never a token. The
// role is the host's own name for it, which prx gives no meaning.
type Caller struct {
	Subject string `json:"subject"`
	Role    string `json:"role"`
}

// ActionDef is an action an element sends, with the access it needs. A
// page lists its actions; one it doesn't list needs the page's own access.
// A writing action's handler ([UseAction]) runs on the server alone, and
// only it may write through host calls.
type ActionDef struct {
	Name   string
	Access string
	Writes bool
}

// Action is an action that needs access, handled where the page runs.
//
// Deprecated: a server function needs its access ([Requires]).
func Action(name, access string) *ActionDef { return &ActionDef{Name: name, Access: access} }

// WriteAction is an action that writes: its handler always runs on the
// server, after the host checked the caller holds access.
//
// Deprecated: write in a server function ([UseServer]).
func WriteAction(name, access string) *ActionDef {
	return &ActionDef{Name: name, Access: access, Writes: true}
}

// Act is a writing action as a component uses it.
type Act struct {
	def *ActionDef
	c   *Ctx
}

// Name is the action elements send.
func (a Act) Name() string { return a.def.Name }

// UseAction handles a writing action of the component's elements: fn runs
// on the server alone, its host calls as the caller and allowed to write.
// In the browser the event goes to the server, and the page shows it
// pending ([UsePending]) and its effect at once ([UseOptimistic]).
//
// Deprecated: write in a server function ([UseServer]).
func UseAction(c *Ctx, def *ActionDef, fn func(h Host, e Event) error) Act {
	c.hook("action")

	if !def.Writes {
		misusef("UseAction(%q): an action that doesn't write is handled with OnEvent", def.Name)
	}

	if c.p.acts[c.key] == nil {
		c.p.acts[c.key] = map[string]actUse{}
	}

	c.p.acts[c.key][def.Name] = actUse{def: def, fn: fn}

	return Act{def: def, c: c}
}

type actUse struct {
	def *ActionDef
	fn  func(h Host, e Event) error
}

// UsePending says whether the action is on its way to the server. In the
// browser it shows at once, and the action isn't sent again meanwhile.
//
// Deprecated: a server function says it is pending ([ServerFunc.Pending]).
func UsePending(c *Ctx, a Act) bool {
	c.hook("pending")

	return c.p.s.pendingOf(a.def.Name)
}

// UseOptimistic is value with each writing action on its way applied by
// change, so the page shows its effect at once. The server's answer
// replaces it; a refusal puts it back and says why.
//
// Deprecated: set the state in the callback before calling the server.
func UseOptimistic[T any](c *Ctx, value T, change func(v T, e Event) T) T {
	c.hook("optimistic")

	for _, e := range c.p.s.inFlight() {
		value = change(value, e)
	}

	return value
}

// UseDeferred is value, behind by a moment in the browser while it
// changes: a search box stays quick while what it filters follows.
func UseDeferred[T any](c *Ctx, value T) T {
	id := c.hook("deferred")
	c.p.touch(id)

	now := mustJSON(value)

	raw, ok := c.p.s.cell(id)
	if !ok || c.p.s.where == Server || string(raw) == string(now) {
		if !ok || string(raw) != string(now) {
			c.p.s.setCell(id, now, false)
		}

		return value
	}

	var old T
	if json.Unmarshal(raw, &old) != nil {
		c.p.s.setCell(id, now, false)

		return value
	}

	c.p.s.defer_(id, now)

	return old
}

// Result is what a read answered, with whether it is on its way, shows an
// earlier answer meanwhile, or failed.
type Result[T any] struct {
	v       T
	loading bool
	err     error
}

// Value is the read's answer, or the zero value while it loads.
func (d Result[T]) Value() T { return d.v }

// Loading says the answer is on its way.
func (d Result[T]) Loading() bool { return d.loading }

// Err says why the read failed.
func (d Result[T]) Err() error { return d.err }

// Ready says the value is the read's answer.
func (d Result[T]) Ready() bool { return !d.loading && d.err == nil }

// Loader is anything that may be loading.
type Loader interface{ Loading() bool }

// Query is what a read gets: its arguments, who asks, and the host its
// calls go through, as the caller and only reading.
type Query struct {
	Host   Host
	Caller Caller
	Lang   string
	Props  map[string]string
	At     time.Time
	Args   []json.RawMessage
	Ctx    context.Context //nolint:containedctx // a read's own
}

// Arg decodes argument i into out.
func (q *Query) Arg(i int, out any) error {
	if i >= len(q.Args) {
		return fmt.Errorf("%w: %d", errNoArg, i)
	}

	if err := json.Unmarshal(q.Args[i], out); err != nil {
		return fmt.Errorf("prx: argument %d: %w", i, err)
	}

	return nil
}

// String is argument i as a string, "" when it isn't one.
func (q *Query) String(i int) string {
	var s string

	_ = q.Arg(i, &s) //nolint:errcheck // "" for none

	return s
}

// Int is argument i as an int, 0 when it isn't one.
func (q *Query) Int(i int) int {
	var n int

	_ = q.Arg(i, &n) //nolint:errcheck // 0 for none

	return n
}

var (
	errNoArg = errors.New("prx: no such argument")
	// ErrRead is a read that failed, with why.
	ErrRead = errors.New("prx: the read failed")
)

// Reader is a read a page makes, by name: the host checks the caller
// holds its access before it runs, and it only reads.
type Reader[T any] struct {
	name   string
	access string
	fn     func(q *Query) (T, error)
}

// Name is the read's name.
func (r *Reader[T]) Name() string { return r.name }

// readEntry is a read as the registry keeps it.
type readEntry struct {
	access string
	run    func(q *Query) (json.RawMessage, error)
}

var reads = map[string]readEntry{}

// Read declares a read: its name, unique in the plugin, the access it
// needs, and what it does. Declare it once, at the package's level.
//
// Deprecated: read in a server function, through the host's client.
func Read[T any](name, access string, fn func(q *Query) (T, error)) *Reader[T] {
	if _, dup := reads[name]; dup {
		panic("prx: two reads named " + name)
	}

	reads[name] = readEntry{access: access, run: func(q *Query) (json.RawMessage, error) {
		v, err := fn(q)
		if err != nil {
			return nil, err
		}

		return json.Marshal(v)
	}}

	return &Reader[T]{name: name, access: access, fn: fn}
}

// Reads are the declared reads' access, by name.
func Reads() map[string]string {
	out := make(map[string]string, len(reads))
	for n, r := range reads {
		out[n] = r.access
	}

	return out
}

// dataID names a read with its arguments.
func dataID(name string, args []any) string {
	if len(args) == 0 {
		return name
	}

	return name + string(mustJSON(args))
}

// DataID names a read with its arguments as JSON, as a page's render
// names it: the host keeps the answers a worker asked for by it.
func DataID(name string, args []json.RawMessage) string {
	if len(args) == 0 {
		return name
	}

	var b strings.Builder

	b.WriteString(name + "[")

	for i, a := range args {
		if i > 0 {
			b.WriteByte(',')
		}

		var c bytes.Buffer
		if json.Compact(&c, a) != nil {
			c.Reset()
			c.Write(a)
		}

		b.Write(c.Bytes())
	}

	b.WriteByte(']')

	return b.String()
}

// UseData is a read's answer for args. On the server it reads at once;
// in the browser an answer it lacks is asked for, and meanwhile the data
// is loading.
//
// Deprecated: call a server function, which answers a [Future].
func UseData[T any](c *Ctx, r *Reader[T], args ...any) Result[T] {
	hid := c.hook("data")
	id := dataID(r.name, args)
	s := c.p.s

	c.p.usedData[id] = true

	if v, ok := s.decoded[id].(T); ok {
		s.last[hid] = id

		return Result[T]{v: v}
	}

	if raw, ok := s.data[id]; ok {
		var v T
		if err := json.Unmarshal(raw, &v); err == nil {
			s.decoded[id] = v
			s.last[hid] = id

			return Result[T]{v: v}
		}
	}

	if why, ok := s.dataErr[id]; ok {
		return Result[T]{err: fmt.Errorf("%w: %s", ErrRead, why)}
	}

	if s.where == Server {
		if err := s.read(id, args, func(q *Query) (any, error) { return r.fn(q) }); err != nil {
			return Result[T]{err: err}
		}

		// the value as JSON carries it, as the browser decodes it
		var v T
		if err := json.Unmarshal(s.data[id], &v); err != nil {
			return Result[T]{err: fmt.Errorf("prx: read %s: %w", r.name, err)}
		}

		s.decoded[id] = v
		s.last[hid] = id

		return Result[T]{v: v}
	}

	c.p.need(id, r.name, args)

	// nothing shows meanwhile: the page keeps what it showed, what this
	// read feeds marked stale, until every answer is in
	c.waiting = true

	return Result[T]{loading: true}
}

// ReadNow is a read's answer for args, as UseData answers it, but keyed by
// the read and its arguments alone rather than by its place: for code that
// reads in a loop or after another read, as many times as it needs, during
// a render or in a handler. It never shows an earlier answer as stale.
//
// Deprecated: call a server function, which answers a [Future].
func ReadNow[T any](c *Ctx, r *Reader[T], args ...any) Result[T] {
	if c.p == nil {
		misusef("ReadNow outside a render or a handler")
	}

	id := dataID(r.name, args)
	s := c.p.s

	if !c.p.done {
		c.p.usedData[id] = true
	} else if s.used != nil {
		s.used[id] = true
	}

	if v, ok := s.decoded[id].(T); ok {
		return Result[T]{v: v}
	}

	if raw, ok := s.data[id]; ok {
		var v T
		if err := json.Unmarshal(raw, &v); err == nil {
			s.decoded[id] = v

			return Result[T]{v: v}
		}
	}

	if why, ok := s.dataErr[id]; ok {
		return Result[T]{err: fmt.Errorf("%w: %s", ErrRead, why)}
	}

	if s.where == Server {
		if err := s.read(id, args, func(q *Query) (any, error) { return r.fn(q) }); err != nil {
			return Result[T]{err: err}
		}

		var v T
		if err := json.Unmarshal(s.data[id], &v); err != nil {
			return Result[T]{err: fmt.Errorf("prx: read %s: %w", r.name, err)}
		}

		s.decoded[id] = v

		return Result[T]{v: v}
	}

	if !c.p.done {
		c.p.need(id, r.name, args)
		c.waiting = true
	}

	return Result[T]{loading: true, err: ErrPending}
}

// ErrPending is a read whose answer is on its way to the browser: render
// what shows meanwhile; the page renders again once it arrives.
var ErrPending = errors.New("prx: the read's answer is on its way")

// Suspense is child, or fallback while data child or waits read is on its
// way: a skeleton the size of what comes, so nothing jumps.
func Suspense(fallback, child Node, waits ...Loader) Node {
	wait := child.waiting

	for _, w := range waits {
		wait = wait || w.Loading()
	}

	if !wait {
		child.waiting = false

		return child
	}

	if child.Key != "" {
		fallback = fallback.Keyed(child.Key)
	}

	return fallback
}

// under says whether key is k or inside it.
func under(key, k string) bool { return key == k || strings.HasPrefix(key, k+"/") }
