package prx_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sideways-works/piperun/prx"
)

// basket takes every kind of callback: a click, a tab's change, a form's
// values, a pager's page, a row's check, a refusal and a dialog's close.
func basket(c *prx.Ctx) prx.Node {
	count := prx.UseState(c, 0)
	tab := prx.UseState(c, "list")
	items := prx.UseState(c, []string{"apple", "banana", "cherry", "damson"})
	page := prx.UseState(c, 1)
	picked := prx.UseState[[]string](c, nil)
	open := prx.UseState(c, false)

	rows := make([]prx.Node, 0, 2)

	for _, it := range items.Get()[(page.Get()-1)*2 : min(len(items.Get()), page.Get()*2)] {
		check := prx.Check(prx.OnClick(func() {
			l := slices.Clone(picked.Get())
			if i := slices.Index(l, it); i >= 0 {
				l = slices.Delete(l, i, i+1)
			} else {
				l = append(l, it)
			}

			picked.Set(l)
		}), "", prx.Plain("Pick "+it))
		rows = append(rows, prx.DataRow(check.Keyed("pick"), prx.Text(prx.Plain(it)).Keyed("name")).Keyed(it))
	}

	return prx.Stack(
		prx.Text(count).Keyed("count"),
		prx.Button(prx.Plain("add"), prx.OnClick(func() { count.Set(count.Get() + 1) })).Keyed("add"),
		prx.Button(prx.Plain("too many"), prx.OnClick(func() error {
			count.Set(99)

			return prx.Refuse(prx.Plain("no more"))
		})).Keyed("refuse"),
		prx.Form(prx.OnSubmit(func(v prx.Values) {
			if name := strings.TrimSpace(v["name"]); name != "" {
				items.Set(append(slices.Clone(items.Get()), name))
			}
		}), prx.Field("name", prx.Plain("Name"))).Keyed("form"),
		prx.Tabs(tab.Ref(), prx.OnChange(tab.Set),
			prx.Tab("list", prx.Plain("List"),
				prx.Data(prx.Plain("Items"), []prx.Head{prx.Col(prx.Plain("Item"))}, rows...).
					Paged(page.Ref(), prx.Plain((len(items.Get())+1)/2), prx.OnPage(page.Set)).Keyed("items"),
				prx.Text(prx.Plain(strconv.Itoa(len(picked.Get()))+" picked")).Keyed("picked"),
			),
			prx.Tab("about", prx.Plain("About"), prx.Text(prx.Plain("a basket"))),
		).Keyed("tabs"),
		prx.Button(prx.Plain("open"), prx.OnClick(func() { open.Set(true) })).Keyed("open"),
		prx.Dialog(prx.Plain("Sure?"), open.Ref(), prx.OnClose(func() { open.Set(false) })).Keyed("dialog"),
	)
}

// sender is the key and action of the element at key.
func sender(t *testing.T, tree prx.Node, key string) prx.Input {
	t.Helper()

	n, ok := prx.Find(&tree, key)
	if !ok {
		t.Fatalf("no element %s", key)
	}

	if !prx.Closed(n.Props.On) {
		t.Fatalf("%s sends %q, not a callback's slot", key, n.Props.On)
	}

	return prx.Input{Key: key, Action: n.Props.On}
}

// Callbacks run on the server and in the browser's worker alike: each
// event, given by the element's key and slot, leaves both with the same
// state and the same tree.
func TestCallbacksRunTheSameInBothRuntimes(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("basket", "viewer", basket))}
	first := handle(t, rt, prx.CallUI, prx.Call{Page: "basket"})

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "basket", Cells: first.State}, nil)
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	tree, st := first.Tree, first.State

	steps := []struct {
		key    string
		value  string
		values map[string]string
		check  func(a prx.Answer) string
	}{
		{key: "root/add", check: cellIs("root.0", "1")},
		{key: "root/add", check: cellIs("root.0", "2")},
		{key: "root/refuse", check: func(a prx.Answer) string {
			if a.Problem == nil || a.Problem.Plain != "no more" || string(a.State["root.0"]) != "2" {
				return "a refusal keeps the count and says why"
			}

			return ""
		}},
		{key: "root/form", values: map[string]string{"name": "elder"}, check: func(a prx.Answer) string {
			if !strings.Contains(string(a.State["root.2"]), "elder") {
				return "the form added nothing"
			}

			return ""
		}},
		{key: "root/tabs/list/items", value: "2", check: cellIs("root.3", "2")},
		{key: "root/tabs/list/items/cherry/pick", check: cellIs("root.4", `["cherry"]`)},
		{key: "root/tabs", value: "about", check: cellIs("root.1", `"about"`)},
		{key: "root/open", check: cellIs("root.5", "true")},
		{key: "root/dialog", check: cellIs("root.5", "false")},
	}

	for i, s := range steps {
		e := sender(t, tree, s.key)
		e.Value, e.Values = s.value, s.values

		a := event(t, rt, "basket", st, e)
		if why := s.check(a); why != "" {
			t.Fatalf("step %d (%s): %s: %s", i, s.key, why, a.State)
		}

		w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
		if w.Error != "" || w.Send != nil {
			t.Fatalf("step %d: the worker answered %+v", i, w)
		}

		if got, want := mustJSON(t, bp.Tree()), mustJSON(t, a.Tree); string(got) != string(want) {
			t.Fatalf("step %d (%s): the browser's tree\n%s\nisn't the server's\n%s", i, s.key, got, want)
		}

		tree, st = a.Tree, a.State
	}
}

func cellIs(cell, want string) func(a prx.Answer) string {
	return func(a prx.Answer) string {
		if string(a.State[cell]) != want {
			return cell + " is " + string(a.State[cell]) + ", not " + want
		}

		return ""
	}
}

// An element's slot names its callback, never its closure: the tree is
// the same however often it renders.
func TestACallbacksActionIsItsSlot(t *testing.T) {
	n := prx.Button(prx.Plain("add"), prx.OnClick(func() {}))
	if n.Props.On != "@click" {
		t.Fatalf("a click's action is %q", n.Props.On)
	}

	if n := prx.Data(prx.Plain("Items"), nil).Selecting(prx.OnClick(func() {}), false).Paged(prx.Plain(1), prx.Plain(2), prx.OnPage(func(int) {})); n.Props.Select != "@select" || n.Props.On != "@page" {
		t.Fatalf("a table's actions are %q and %q", n.Props.Select, n.Props.On)
	}

	if !prx.Closed("@change") || prx.Closed("add") || prx.Closed("@") {
		t.Fatal("a slot is an @ and its name")
	}
}

// fakeHost answers host calls for a test: page.require from what the
// caller holds, the rest from answer.
type fakeHost struct {
	holds  []string
	calls  *[]prx.HostCall
	answer func(c prx.HostCall) (any, error)
}

func (h fakeHost) Ask(c prx.HostCall, out any) error {
	if h.calls != nil {
		*h.calls = append(*h.calls, c)
	}

	var v any

	switch {
	case c.Call == prx.HostRequire:
		v = slices.Contains(h.holds, c.Key)
	case h.answer != nil:
		var err error
		if v, err = h.answer(c); err != nil {
			return err
		}
	default:
		return &prx.HostError{Call: c.Call, Why: "no such call"}
	}

	if out == nil {
		return nil
	}

	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("the answer: %w", err)
	}

	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("the answer: %w", err)
	}

	return nil
}

// handleWith answers one runtime call with a host.
func handleWith(t *testing.T, rt *prx.Runtime, call string, c prx.Call, host prx.Host) prx.Answer {
	t.Helper()

	out, err := rt.Handle(context.Background(), call, mustJSON(t, c), host)
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}

	var a prx.Answer
	if err := json.Unmarshal(out, &a); err != nil {
		t.Fatal(err)
	}

	return a
}

var errNotYours = errors.New("not yours")

// orders has a server function bound to a button, which needs an access,
// and a closure that calls one.
func orders(c *prx.Ctx) prx.Node {
	cancelled := prx.UseState(c, 0)
	note := prx.UseState(c, "")

	cancel := prx.UseServer(c, func(context.Context) error {
		cancelled.Set(cancelled.Get() + 1)

		return nil
	}, prx.Requires("orders:cancel"))

	refuse := prx.UseServer(c, func(context.Context) error { return errNotYours })

	return prx.Stack(
		prx.Text(cancelled).Keyed("cancelled"),
		prx.Text(note).Keyed("note"),
		prx.Button(prx.Plain("cancel"), prx.OnClick(cancel)).Keyed("cancel"),
		prx.Button(prx.Plain("cancel and note"), prx.OnClick(func() error {
			note.Set("asked")

			return cancel.Call()
		})).Keyed("both"),
		prx.Button(prx.Plain("refuse"), prx.OnClick(refuse)).Keyed("refuse"),
		prx.Text(prx.Plain(strconv.FormatBool(cancel.Pending()))).Keyed("pending"),
	)
}

// A server function bound to a button says what it requires in the tree,
// for the gateway to check; it runs on the server, and in the browser goes
// there, shown pending meanwhile.
func TestAServerFunctionOnAButtonGoesToTheServer(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("orders", "viewer", orders))}
	first := handle(t, rt, prx.CallUI, prx.Call{Page: "orders"})

	btn, _ := prx.Find(&first.Tree, "root/cancel")
	if btn.Props.On != "@click" || btn.Props.Server["@click"] != "orders:cancel" {
		t.Fatalf("the button says %q and %v", btn.Props.On, btn.Props.Server)
	}

	if both, _ := prx.Find(&first.Tree, "root/both"); both.Props.Server != nil {
		t.Fatalf("a closure's button runs no server function itself: %v", both.Props.Server)
	}

	e := prx.Input{Key: "root/cancel", Action: "@click"}

	// the gateway checked the button's access before this call
	if a := handleWith(t, rt, prx.CallUI, prx.Call{Page: "orders", State: first.State, Event: &e}, fakeHost{}); string(a.State["root.0"]) != "1" {
		t.Fatalf("the server function didn't run: %s", a.State)
	}

	bp, _ := prx.StartPage(rt.App, prx.WorkerIn{Page: "orders", Cells: first.State}, nil)

	w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
	if w.Send == nil || w.Send.Key != e.Key {
		t.Fatalf("the worker kept a server function: %+v", w)
	}

	if p, _ := prx.Find(new(bp.Tree()), "root/pending"); p.Props.Text.Plain != "true" {
		t.Fatalf("the page doesn't show it pending: %+v", p.Props.Text)
	}

	// once on its way it isn't sent again
	if w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e}); w.Send != nil {
		t.Fatal("a pending server function was sent twice")
	}

	bp.Handle(prx.WorkerIn{Op: prx.WorkerSettle, Action: e.Action})

	if p, _ := prx.Find(new(bp.Tree()), "root/pending"); p.Props.Text.Plain != "false" {
		t.Fatal("the answer didn't settle it")
	}
}

// A closure that calls a server function goes to the server whole in the
// browser; there, the gateway is asked whether the caller holds what it
// requires first, and a refusal reaches the page with the state as it
// was.
func TestAServerFunctionAClosureCallsIsCheckedFirst(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("orders", "viewer", orders))}
	first := handle(t, rt, prx.CallUI, prx.Call{Page: "orders"})
	e := prx.Input{Key: "root/both", Action: "@click"}

	bp, _ := prx.StartPage(rt.App, prx.WorkerIn{Page: "orders", Cells: first.State}, nil)
	if w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e}); w.Send == nil || len(w.Cells) > 0 {
		t.Fatalf("the browser kept a closure that calls the server: %+v", w)
	}

	var calls []prx.HostCall

	refused := handleWith(t, rt, prx.CallUI, prx.Call{Page: "orders", State: first.State, Event: &e}, fakeHost{calls: &calls})
	if refused.Problem == nil || !strings.Contains(fmt.Sprint(refused.Problem.Plain), "orders:cancel") {
		t.Fatalf("the refusal didn't reach the page: %+v", refused.Problem)
	}

	if string(refused.State["root.0"]) != "0" || string(refused.State["root.1"]) != `""` {
		t.Fatalf("a refusal changed the state: %s", refused.State)
	}

	if len(calls) != 1 || calls[0].Call != prx.HostRequire || calls[0].Key != "orders:cancel" {
		t.Fatalf("the gateway wasn't asked first: %+v", calls)
	}

	held := handleWith(t, rt, prx.CallUI, prx.Call{Page: "orders", State: first.State, Event: &e}, fakeHost{holds: []string{"orders:cancel"}})
	if held.Problem != nil || string(held.State["root.0"]) != "1" || string(held.State["root.1"]) != `"asked"` {
		t.Fatalf("a caller who holds it was refused: %+v %s", held.Problem, held.State)
	}

	failed := handleWith(t, rt, prx.CallUI, prx.Call{Page: "orders", State: first.State, Event: &prx.Input{Key: "root/refuse", Action: "@click"}}, fakeHost{})
	if failed.Problem == nil || failed.Problem.Plain != errNotYours.Error() {
		t.Fatalf("a failing server function shows %+v", failed.Problem)
	}
}

// describe names what server functions require.
func TestDescribeNamesWhatServerFunctionsRequire(t *testing.T) {
	prx.RegisterRequires("orders:read")

	d, err := (&prx.Runtime{App: app(prx.Page("orders", "viewer", orders))}).Describe()
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(d.Requires, "orders:read") || !slices.Contains(d.Requires, "fx:double") {
		t.Fatalf("describe names %v", d.Requires)
	}

	if fs, ok := d.Functions["fx-odd"]; d.Functions["fx-double"] != "fx:double" || !ok || fs != "" {
		t.Fatalf("describe's server functions are %v", d.Functions)
	}

	if _, ok := d.Reads["fx-double"]; ok {
		t.Fatalf("a server function is among the reads: %v", d.Reads)
	}
}
