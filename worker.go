package prx

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A page in the browser runs in a Web Worker, compiled to WebAssembly from
// the same components: it takes over from the server's first render once
// it holds the same tree, state and data, then renders tabs, filters,
// sorting and paging over what it read itself. A read it lacks goes to the
// host as data, a writing action to the server; it answers patches.

// WorkerIn is one message the page's host sends the worker for a page:
// start it from the server's render, an event, a read's answer, cells the
// server pushed, or the server's answer to a writing event.
type WorkerIn struct {
	Op         string                     `json:"op"`
	Page       string                     `json:"page,omitempty"`
	Env        Env                        `json:"env"`
	Cells      map[string]json.RawMessage `json:"cells,omitempty"`
	Data       map[string]json.RawMessage `json:"data,omitempty"`
	DataErrors map[string]string          `json:"data_errors,omitempty"`
	Event      *Input                     `json:"event,omitempty"`
	ID         string                     `json:"id,omitempty"`
	Value      json.RawMessage            `json:"value,omitempty"`
	Error      string                     `json:"error,omitempty"`
	Action     string                     `json:"action,omitempty"`
	Problem    *Value                     `json:"problem,omitempty"`
}

// The worker's ops.
const (
	WorkerStart  = "start"
	WorkerEvent  = "event"
	WorkerData   = "data"
	WorkerCells  = "cells"
	WorkerSettle = "settle"
	WorkerClose  = "close"
	// WorkerProps is a new address for the page: it renders as freshly
	// opened there, its state from the new props, with the answers it holds,
	// under a transition as any change.
	WorkerProps = "props"
)

// WorkerOut is the worker's answer: the tree it started with, or a patch;
// the reads it lacks; a writing event for the server; the cells it
// changed, for the host to keep; and a refusal's words.
type WorkerOut struct {
	Tree    *Node                      `json:"tree,omitempty"`
	Ops     []Op                       `json:"ops,omitempty"`
	Needs   []Need                     `json:"needs,omitempty"`
	Send    *Input                     `json:"send,omitempty"`
	Cells   map[string]json.RawMessage `json:"cells,omitempty"`
	Problem *Value                     `json:"problem,omitempty"`
	Error   string                     `json:"error,omitempty"`
	// Pending is a transition waiting for its reads: what it will change
	// shows stale meanwhile.
	Pending bool `json:"pending,omitempty"`
}

// deferWait is how long a deferred value lags while it changes.
const deferWait = 150 * time.Millisecond

// BrowserPage is one page as the worker runs it.
type BrowserPage struct {
	mu     sync.Mutex
	quiet  atomic.Bool
	s      *session
	cancel context.CancelFunc
	tree   Node
	cells  map[string]json.RawMessage
	// sent are the cells the host holds as the worker last told it.
	sent  map[string]json.RawMessage
	push  func(WorkerOut)
	timer *time.Timer
	asked map[string]bool
	// clock times the looks at hidden tabs.
	clock clock
	// moving is a change waiting for its reads; base the tree it started
	// from, before its stale marks.
	moving bool
	base   Node
	// warming are the hidden tabs still to look at, a step at a time;
	// warmRun counts the plans, warmed is the state last looked at.
	warming  []Input
	warmRun  int
	warmStop func()
	warmed   string
	// warmCount and warmSize are the reads and bytes each hidden tab read
	// ahead, warmOf the tab each read was for.
	warmCount map[string]int
	warmSize  map[string]int
	warmOf    map[string]string
}

// StartPage starts a page in the browser from the server's render: its
// state and the reads it rendered from. push hears changes the page makes
// on its own, from an effect or a deferred value catching up.
func StartPage(app Component, in WorkerIn, push func(WorkerOut)) (*BrowserPage, WorkerOut) {
	pages, err := pagesOf(app)
	if err != nil {
		return nil, WorkerOut{Error: err.Error()}
	}

	p, err := pageNamed(pages, in.Page)
	if err != nil {
		return nil, WorkerOut{Error: err.Error()}
	}

	if err := p.CheckProps(in.Env.Props); err != nil {
		return nil, WorkerOut{Error: err.Error()}
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := newSession(ctx, p, Browser, in.Env)
	s.loadCells(in.Cells)
	s.loadData(in.Data, in.DataErrors)

	bp := &BrowserPage{s: s, cancel: cancel, push: push, sent: maps.Clone(in.Cells), asked: map[string]bool{}, clock: realClock{},
		warmCount: map[string]int{}, warmSize: map[string]int{}, warmOf: map[string]string{}}
	// a set the page's own message makes renders with its answer
	s.dirty = func() {
		if !bp.quiet.Load() {
			go bp.flush()
		}
	}

	bp.mu.Lock()
	defer bp.mu.Unlock()

	tree, err := s.render()
	if err != nil {
		return nil, WorkerOut{Error: err.Error()}
	}

	bp.tree, bp.cells = tree, s.Cells()
	bp.after()

	out := WorkerOut{Tree: &tree, Needs: bp.needs(), Cells: bp.deltas()}
	bp.planWarm()

	return bp, out
}

// Handle answers one message for the page.
func (bp *BrowserPage) Handle(in WorkerIn) WorkerOut {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	bp.quiet.Store(true)
	out := bp.handle(in)
	bp.quiet.Store(false)

	// a set from elsewhere meanwhile renders on its own
	if in.Op != WorkerClose && !maps.EqualFunc(bp.s.Cells(), bp.cells, func(a, b json.RawMessage) bool { return string(a) == string(b) }) {
		go bp.flush()
	}

	return out
}

func (bp *BrowserPage) handle(in WorkerIn) WorkerOut {
	var out WorkerOut

	switch in.Op {
	case WorkerEvent:
		if in.Event == nil {
			return WorkerOut{Error: "an event without one"}
		}

		o, err := bp.s.event(*in.Event)
		if err != nil {
			return WorkerOut{Error: err.Error()}
		}

		out.Problem = o.problem
		if o.toServer {
			out.Send = in.Event
		}
	case WorkerData:
		bp.answers(in)
	case WorkerCells:
		bp.s.loadCells(in.Cells)

		// what the server set, the host holds already
		maps.Copy(bp.sent, in.Cells)
	case WorkerSettle:
		bp.s.settle(in.Action)
		bp.s.forgetUnused()
		clear(bp.warmCount)
		clear(bp.warmSize)

		out.Problem = in.Problem
	case WorkerProps:
		if err := bp.s.page.CheckProps(in.Env.Props); err != nil {
			return WorkerOut{Error: err.Error()}
		}

		bp.s.reopen(in.Env.Props)
		// the host starts the page's state anew too
		clear(bp.sent)
	case WorkerClose:
		bp.close()

		return WorkerOut{}
	default:
		return WorkerOut{Error: fmt.Sprintf("no op %q", in.Op)}
	}

	ops, pending, err := bp.renderOps()
	if err != nil {
		return WorkerOut{Error: err.Error()}
	}

	out.Ops, out.Needs, out.Cells, out.Pending = ops, bp.needs(), bp.deltas(), pending
	bp.planWarm()

	return out
}

// answers takes reads' answers, one or several.
func (bp *BrowserPage) answers(in WorkerIn) {
	if in.ID != "" {
		if in.Error != "" {
			in.DataErrors = map[string]string{in.ID: in.Error}
		} else {
			in.Data = map[string]json.RawMessage{in.ID: in.Value}
		}
	}

	for id, v := range in.Data {
		delete(bp.asked, id)

		if tab, ok := bp.warmOf[id]; ok {
			bp.warmSize[tab] += len(v)
		}
	}

	for id := range in.DataErrors {
		delete(bp.asked, id)
	}

	bp.s.loadData(in.Data, in.DataErrors)
}

// renderOps renders the page and answers what changed since the last, and
// whether a change still waits for reads. Every change is a transition:
// while its reads are on their way the page keeps what shows, the parts
// that depend on what is pending marked stale, and its patch comes whole
// once nothing waits.
func (bp *BrowserPage) renderOps() ([]Op, bool, error) {
	s := bp.s

	tree, err := s.render()
	if err != nil {
		return nil, false, err
	}

	if len(s.needs) > 0 {
		if !bp.moving {
			bp.moving, bp.base = true, bp.tree
		}

		marked := markStale(bp.base, &tree, bp.cells, s.Cells())
		ops := Diff(&bp.tree, &marked, bp.cells, bp.cells)
		bp.tree = marked

		return ops, true, nil
	}

	bp.moving = false
	cells := s.Cells()
	ops := Diff(&bp.tree, &tree, bp.cells, cells)
	bp.tree, bp.cells = tree, cells
	bp.after()

	return ops, false, nil
}

// warmPause is the wait before each look at a hidden tab, so a person's
// event goes first.
const warmPause = 10 * time.Millisecond

// planWarm plans a look at what each hidden tab would read, so a switch to
// one reads nothing: once no read is on its way, a tab at a time, and not
// again for a state and answers already looked at. What a look lacks is
// pushed as needs.
func (bp *BrowserPage) planWarm() {
	if len(bp.asked) > 0 || bp.push == nil {
		bp.stopWarm()

		return
	}

	cells := bp.s.Cells()
	rest := maps.Clone(cells)

	var hidden []Input

	walkTabs(bp.tree, func(tabs Node, current string) {
		// which tab shows changes no tab's reads: a switch looks again at nothing
		delete(rest, tabs.Props.Value.Cell)

		for _, t := range tabs.Children {
			if k := t.Key[strings.LastIndexByte(t.Key, '/')+1:]; k != current {
				hidden = append(hidden, Input{Key: tabs.Key, Action: tabs.Props.On, Value: k})
			}
		}
	}, cells)

	ids := slices.Sorted(maps.Keys(bp.s.data))
	ids = append(ids, slices.Sorted(maps.Keys(bp.s.dataErr))...)
	seen := string(mustJSON([]any{rest, ids}))

	// a look at this state is under way, or done
	if seen == bp.warmed {
		return
	}

	bp.stopWarm()

	if len(hidden) == 0 {
		return
	}

	bp.warmed, bp.warming = seen, hidden
	bp.nextWarm()
}

func (bp *BrowserPage) stopWarm() {
	bp.warmRun++
	bp.warming, bp.warmed = nil, ""

	if bp.warmStop != nil {
		bp.warmStop()
		bp.warmStop = nil
	}
}

func (bp *BrowserPage) nextWarm() {
	run := bp.warmRun
	bp.warmStop = bp.clock.AfterFunc(warmPause, func() { bp.warmStep(run) })
}

// warmStep looks at one hidden tab.
func (bp *BrowserPage) warmStep(run int) {
	bp.mu.Lock()

	if run != bp.warmRun || len(bp.warming) == 0 {
		bp.mu.Unlock()

		return
	}

	e := bp.warming[0]
	bp.warming = bp.warming[1:]
	needs := bp.aside(e)

	bp.warmStop = nil
	if len(bp.warming) > 0 {
		bp.nextWarm()
	}

	push := bp.push
	bp.mu.Unlock()

	if len(needs) > 0 {
		push(WorkerOut{Needs: needs})
	}
}

// aside renders the page as an event would leave it and answers the reads
// that render lacks, then puts the page's state back. The worker runs one
// goroutine at a time, so nothing else sees the state meanwhile.
func (bp *BrowserPage) aside(e Event) []Need {
	s := bp.s
	cells, last, deferred, pending := s.Cells(), maps.Clone(s.last), maps.Clone(s.deferred), slices.Clone(s.pending)
	dirty, onSet := s.dirty, s.onSet
	s.dirty, s.onSet = nil, nil

	defer func() {
		s.cmu.Lock()
		s.cells = cells
		s.cmu.Unlock()

		s.last, s.deferred, s.pending = last, deferred, pending
		s.dirty, s.onSet = dirty, onSet
	}()

	s.cmu.Lock()
	s.cells = maps.Clone(cells)
	s.cmu.Unlock()

	if o, err := s.event(e); err != nil || o.problem != nil || o.toServer {
		return nil
	}

	p := newPass(s)
	if _, err := p.run(); err != nil {
		return nil
	}

	// a tab reads ahead what its first view needs, within the page's budget
	reads, size := s.page.prefetch()
	tab := e.Key + "=" + e.Value

	var out []Need

	for _, n := range p.needs {
		if bp.warmCount[tab] >= reads || bp.warmSize[tab] >= size {
			break
		}

		if !bp.asked[n.ID] {
			bp.asked[n.ID] = true
			bp.warmOf[n.ID] = tab
			bp.warmCount[tab]++

			out = append(out, n)
		}
	}

	return out
}

// walkTabs calls fn with each set of tabs that switches by an event, and
// the tab it shows.
func walkTabs(n Node, fn func(tabs Node, current string), cells map[string]json.RawMessage) {
	if n.Type == TypeTabs && n.Props.On != "" && n.Props.Value != nil {
		fn(n, shownValue(*n.Props.Value, cells))
	}

	for _, c := range n.Children {
		walkTabs(c, fn, cells)
	}
}

// shownValue is a plain value or a cell's, as a string.
func shownValue(v Value, cells map[string]json.RawMessage) string {
	if v.Cell != "" {
		var s string

		_ = json.Unmarshal(cells[v.Cell], &s) //nolint:errcheck // "" for none

		return s
	}

	if s, ok := v.Plain.(string); ok {
		return s
	}

	return fmt.Sprint(v.Plain)
}

// needs are the reads the last render lacked that weren't asked for yet.
func (bp *BrowserPage) needs() []Need {
	var out []Need

	for _, n := range bp.s.needs {
		if !bp.asked[n.ID] {
			bp.asked[n.ID] = true
			out = append(out, n)
		}
	}

	return out
}

// deltas are the cells the host doesn't hold as they are now.
func (bp *BrowserPage) deltas() map[string]json.RawMessage {
	var out map[string]json.RawMessage

	for k, v := range bp.cells {
		if old, ok := bp.sent[k]; !ok || string(old) != string(v) {
			if out == nil {
				out = map[string]json.RawMessage{}
			}

			out[k] = v
			bp.sent[k] = v
		}
	}

	// a component that went takes its cells with it in the server's next
	// render; the host isn't told
	return out
}

// after starts the effects a render mounted, ends those of components
// that went, and lets deferred values catch up.
func (bp *BrowserPage) after() {
	s := bp.s

	for id, fn := range s.effects {
		if _, ok := s.running[id]; ok {
			continue
		}

		ctx, cancel := context.WithCancel(s.ctx)
		s.running[id] = cancel

		go func() {
			defer func() { _ = recover() }() //nolint:errcheck // an effect that fails ends alone

			fn(ctx)
		}()
	}

	for id, cancel := range s.running {
		if _, ok := s.effects[id]; !ok {
			cancel()
			delete(s.running, id)
		}
	}

	if len(s.deferred) > 0 {
		if bp.timer != nil {
			bp.timer.Stop()
		}

		late := maps.Clone(s.deferred)
		clear(s.deferred)

		bp.timer = time.AfterFunc(deferWait, func() {
			s.loadCells(late)
			bp.flush()
		})
	}
}

// flush renders a change the page made on its own and pushes its patch.
func (bp *BrowserPage) flush() {
	bp.mu.Lock()

	was := bp.moving
	ops, pending, err := bp.renderOps()
	out := WorkerOut{Ops: ops, Needs: bp.needs(), Cells: bp.deltas(), Pending: pending}

	if err != nil {
		out = WorkerOut{Error: err.Error()}
	} else {
		bp.planWarm()
	}

	bp.mu.Unlock()

	if bp.push != nil && (len(out.Ops) > 0 || len(out.Needs) > 0 || len(out.Cells) > 0 || out.Error != "" || was != pending) {
		bp.push(out)
	}
}

func (bp *BrowserPage) close() {
	bp.cancel()
	bp.stopWarm()

	if bp.timer != nil {
		bp.timer.Stop()
	}
}

// Tree is the page's tree as last rendered.
func (bp *BrowserPage) Tree() Node {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	return bp.tree
}
