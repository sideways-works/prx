package prx_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sideways-works/prx"
)

// handle answers one runtime call for a test.
func handle(t *testing.T, rt *prx.Runtime, call string, c prx.Call) prx.Answer {
	t.Helper()

	in, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}

	out, err := rt.Handle(context.Background(), call, in, nil)
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}

	var a prx.Answer
	if err := json.Unmarshal(out, &a); err != nil {
		t.Fatal(err)
	}

	return a
}

// mustJSON is v as JSON, failing the test when it isn't.
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

// event applies an event to a page's state as the host does.
func event(t *testing.T, rt *prx.Runtime, page string, st map[string]json.RawMessage, e prx.Event) prx.Answer {
	t.Helper()

	return handle(t, rt, prx.CallUI, prx.Call{Page: page, State: st, Event: &e})
}

func counter(c *prx.Ctx) prx.Node {
	n := prx.UseState(c, 0)
	title := prx.UseState(c, "Count")

	prx.OnEvent(c, func(e prx.Event) error {
		switch e.Action {
		case "add":
			n.Set(n.Get() + 1)
		case "title":
			title.Set(e.Value)
		case "refuse":
			n.Set(99)

			return prx.Refuse(prx.T("no"))
		}

		return nil
	})

	return prx.Stack(
		prx.Heading(title),
		prx.Text(n).Keyed("count"),
		prx.Text(prx.Plain(fmt.Sprintf("%03d", n))).Keyed("padded"),
		prx.Button(prx.Plain("add"), "add").Keyed("add"),
	)
}

func app(pages ...prx.PageDef) prx.Component {
	return func(*prx.Ctx) prx.Node { return prx.Pages(pages...) }
}

func TestAStateFormatsItself(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("counter", "viewer", counter))}

	a := handle(t, rt, prx.CallUI, prx.Call{Page: "counter"})
	if got := string(a.State["root.0"]); got != "0" {
		t.Fatalf("the count's cell is %s", got)
	}

	a = event(t, rt, "counter", a.State, prx.Event{Key: "root/add", Action: "add"})

	padded, _ := prx.Find(&a.Tree, "root/padded")
	if padded.Props.Text.Plain != "001" {
		t.Fatalf("Sprintf %%03d of the state printed %v", padded.Props.Text.Plain)
	}
}

func TestTextGivenTheStateFollowsItAlone(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("counter", "viewer", counter))}

	first := handle(t, rt, prx.CallUI, prx.Call{Page: "counter"})

	count, _ := prx.Find(&first.Tree, "root/count")
	if count.Props.Text.Cell != "root.0" {
		t.Fatalf("the text shows %+v, not the state", count.Props.Text)
	}

	next := event(t, rt, "counter", first.State, prx.Event{Key: "root/add", Action: "add"})

	var cells []string

	for _, op := range prx.Diff(&first.Tree, &next.Tree, first.State, next.State) {
		if op.Op != prx.OpCell {
			if op.Key == "root/padded" {
				continue
			}

			t.Fatalf("the change replaced an element: %+v", op)
		}

		cells = append(cells, op.ID+"="+string(op.V))
	}

	if strings.Join(cells, " ") != "root.0=1" {
		t.Fatalf("the patch's cells are %v", cells)
	}
}

func TestARefusalKeepsTheStateAndSaysWhy(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("counter", "viewer", counter))}

	first := handle(t, rt, prx.CallUI, prx.Call{Page: "counter"})
	a := event(t, rt, "counter", first.State, prx.Event{Key: "root/add", Action: "refuse"})

	if a.Problem == nil || a.Problem.Key != "no" {
		t.Fatalf("the refusal says %+v", a.Problem)
	}

	if string(a.State["root.0"]) != "0" {
		t.Fatalf("a refused event changed the count to %s", a.State["root.0"])
	}
}

func TestHooksThatChangeOrderAreRefused(t *testing.T) {
	flip := func(c *prx.Ctx) prx.Node {
		on := prx.UseState(c, false)
		prx.OnEvent(c, func(prx.Event) error { on.Set(true); return nil })

		if on.Get() {
			prx.UseEffect(c, func(context.Context) {})
		} else {
			prx.UseState(c, 1)
		}

		return prx.Button(prx.Plain("flip"), "flip").Keyed("flip")
	}

	rt := &prx.Runtime{App: app(prx.Page("p", "viewer", flip))}
	first := handle(t, rt, prx.CallUI, prx.Call{Page: "p"})

	in := mustJSON(t, prx.Call{Page: "p", State: first.State, Event: &prx.Event{Key: "root/flip", Action: "flip"}})

	_, err := rt.Handle(context.Background(), prx.CallUI, in, nil)
	if err == nil || !strings.Contains(err.Error(), "hooks") {
		t.Fatalf("a render whose hooks changed answered %v", err)
	}
}

func TestAMountedComponentKeepsItsOwnStateAndEvents(t *testing.T) {
	child := func(c *prx.Ctx) prx.Node {
		hits := prx.UseState(c, 0)
		prx.OnEvent(c, func(prx.Event) error { hits.Set(hits.Get() + 1); return nil })

		return prx.Row(prx.Text(hits), prx.Button(prx.Plain("hit"), "hit").Keyed("hit"))
	}

	page := func(c *prx.Ctx) prx.Node {
		n := prx.UseState(c, 0)
		prx.OnEvent(c, func(prx.Event) error { n.Set(n.Get() + 1); return nil })

		return prx.Stack(prx.Text(n), prx.Mount(c, "child", child))
	}

	rt := &prx.Runtime{App: app(prx.Page("p", "viewer", page))}
	first := handle(t, rt, prx.CallUI, prx.Call{Page: "p"})
	a := event(t, rt, "p", first.State, prx.Event{Key: "root/child/hit", Action: "hit"})

	if string(a.State["root/child.0"]) != "1" || string(a.State["root.0"]) != "0" {
		t.Fatalf("the child's event went elsewhere: %v", a.State)
	}
}

func TestAnEffectRunsWithItsWatchesChangesAndEnds(t *testing.T) {
	var cancelled atomic.Bool

	page := func(c *prx.Ctx) prx.Node {
		builds := prx.UseState(c, 0)

		prx.UseEffect(c, func(ctx context.Context) {
			for range prx.Watch(ctx, prx.Source{Kind: "builds", Repo: "r"}) {
				builds.Set(builds.Get() + 1)
			}

			go func() {
				<-ctx.Done()
				cancelled.Store(true)
			}()
		})

		return prx.Text(builds)
	}

	rt := &prx.Runtime{App: app(prx.Page("p", "viewer", page))}
	first := handle(t, rt, prx.CallUI, prx.Call{Page: "p"})

	if len(first.Effects) != 1 {
		t.Fatalf("the page names effects %v", first.Effects)
	}

	mount := handle(t, rt, prx.CallNotify, prx.Call{Page: "p", State: first.State, Effect: first.Effects[0]})
	if len(mount.Watches) != 1 || mount.Watches[0] != (prx.Source{Kind: "builds", Repo: "r"}) {
		t.Fatalf("the effect watches %v", mount.Watches)
	}

	two := []prx.Change{{Source: prx.Source{Kind: "builds", Repo: "r"}, Key: "b/1"}, {Source: prx.Source{Kind: "builds", Repo: "r"}, Key: "b/2"}}

	a := handle(t, rt, prx.CallNotify, prx.Call{Page: "p", State: mount.State, Effect: first.Effects[0], Changes: two})
	if string(a.State["root.0"]) != "2" {
		t.Fatalf("two builds counted %s", a.State["root.0"])
	}

	deadline := time.Now().Add(time.Second)
	for !cancelled.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	if !cancelled.Load() {
		t.Fatal("the effect's context lived past its run")
	}
}

func TestUseServerRunsOnTheServerAlone(t *testing.T) {
	var runs atomic.Int32

	page := func(c *prx.Ctx) prx.Node {
		open := prx.UseState(c, 0)

		prx.UseServer(c, func(ctx context.Context) {
			runs.Add(1)
			open.Set(7)
			<-ctx.Done()
		})

		return prx.Text(open)
	}

	rt := &prx.Runtime{App: app(prx.Page("p", "viewer", page))}

	first := handle(t, rt, prx.CallUI, prx.Call{Page: "p"})
	if runs.Load() != 0 || len(first.Servers) != 1 {
		t.Fatalf("a render ran the server body %d times; servers %v", runs.Load(), first.Servers)
	}

	// the browser's worker never runs it
	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "p", Cells: first.State}, nil)
	if out.Error != "" || bp == nil {
		t.Fatal(out.Error)
	}

	bp.Handle(prx.WorkerIn{Op: prx.WorkerClose})

	if runs.Load() != 0 {
		t.Fatal("the browser ran the server body")
	}

	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan map[string]json.RawMessage, 4)

	host := hostFunc(func(c prx.HostCall) prx.HostAnswer {
		var cells map[string]json.RawMessage

		if json.Unmarshal(c.Body, &cells) != nil {
			return prx.HostAnswer{Call: c.Call, ID: c.ID, Error: "not cells"}
		}

		got <- cells

		return prx.HostAnswer{Call: c.Call, ID: c.ID}
	})

	in := mustJSON(t, prx.Call{Page: "p", State: first.State, Server: first.Servers[0]})
	done := make(chan error, 1)

	go func() {
		_, err := rt.Handle(ctx, prx.CallSource, in, host)
		done <- err
	}()

	select {
	case cells := <-got:
		if string(cells["root.0"]) != "7" {
			t.Fatalf("the server run sent %v", cells)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server run sent nothing")
	}

	cancel()

	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if runs.Load() != 1 || rt.Running() != 0 {
		t.Fatalf("runs %d, still running %d", runs.Load(), rt.Running())
	}
}

func TestUseDependencyOutsideUseServerIsAnError(t *testing.T) {
	page := func(c *prx.Ctx) prx.Node {
		_ = prx.UseDependency[*strings.Builder](c)

		return prx.None()
	}

	rt := &prx.Runtime{App: app(prx.Page("p", "viewer", page))}
	in := mustJSON(t, prx.Call{Page: "p"})

	_, err := rt.Handle(context.Background(), prx.CallUI, in, nil)

	var m *prx.MisuseError
	if !errors.As(err, &m) || !strings.Contains(m.What, "outside a UseServer body") {
		t.Fatalf("UseDependency in a render answered %v", err)
	}
}

type hostFunc func(c prx.HostCall) prx.HostAnswer

func (f hostFunc) Ask(c prx.HostCall, out any) error {
	a := f(c)
	if a.Error != "" {
		return &prx.HostError{Call: c.Call, Why: a.Error}
	}

	if out != nil && len(a.Answer) > 0 {
		if err := json.Unmarshal(a.Answer, out); err != nil {
			return fmt.Errorf("the answer: %w", err)
		}
	}

	return nil
}
