package prx_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sideways-works/piperun/prx"
)

var fruits = []string{"apple", "banana", "cherry", "damson", "elder", "fig", "grape"}

// listFruits reads fruits matching a query, a page of three at a time.
var listFruits = prx.Read("fruits", "viewer", func(q *prx.Query) ([]string, error) {
	var out []string

	for _, f := range fruits {
		if strings.Contains(f, q.String(0)) {
			out = append(out, f)
		}
	}

	return out, nil
})

var dropFruit = prx.WriteAction("drop", "operator")

// shop has tabs that switch in the browser, a deferred search, and a
// writing action shown at once.
func shop(c *prx.Ctx) prx.Node {
	tab := prx.UseState(c, "list")
	q := prx.UseState(c, "")
	shown := prx.UseDeferred(c, q.Get())
	rows := prx.UseData(c, listFruits, shown)

	prx.OnEvent(c, func(e prx.Event) error {
		switch e.Action {
		case "tab":
			tab.Set(e.Value)
		case "search":
			q.Set(e.Values["q"])
		}

		return nil
	})

	drop := prx.UseAction(c, dropFruit, func(h prx.Host, e prx.Event) error {
		return h.Ask(prx.HostCall{Call: "state.delete", Key: e.Value}, nil)
	})
	pending := prx.UsePending(c, drop)
	list := prx.UseOptimistic(c, rows.Value(), func(v []string, e prx.Event) []string {
		return slices.DeleteFunc(slices.Clone(v), func(f string) bool { return f == e.Value })
	})

	items := make([]prx.Node, 0, len(list))
	for _, f := range list {
		items = append(items, prx.Item(prx.Text(prx.Plain(f)), prx.Button(prx.Plain("drop"), drop.Name()).Arg(f).Keyed("drop")).Keyed(f))
	}

	return prx.Stack(
		prx.Form("search", prx.Field("q", prx.Plain("Search"))).Keyed("search"),
		prx.Tabs(tab.Ref(), "tab",
			prx.Tab("list", prx.Plain("List"),
				prx.Suspense(prx.Skeleton.Rows(3), prx.List(items...).Keyed("items"), rows)),
			prx.Tab("about", prx.Plain("About"), prx.Text(prx.Plain(strconv.FormatBool(pending)))),
		).Keyed("tabs"),
	)
}

func shopRuntime() *prx.Runtime {
	return &prx.Runtime{App: app(prx.Page("shop", "viewer", shop, dropFruit))}
}

// TestTheBrowserRendersTheServersTreeByteForByte is the parity the
// takeover rests on: from the server's state and data, the worker renders
// the same tree, before and after events.
func TestTheBrowserRendersTheServersTreeByteForByte(t *testing.T) {
	rt := shopRuntime()
	server := handle(t, rt, prx.CallUI, prx.Call{Page: "shop"})

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "shop", Cells: server.State, Data: server.Data}, nil)
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	if len(out.Needs) != 0 || len(out.Cells) != 0 {
		t.Fatalf("the takeover needs %v and changes %v", out.Needs, out.Cells)
	}

	same(t, server.Tree, *out.Tree)

	// a tab switches in the worker; the server agrees on the result
	e := prx.Event{Key: "root/tabs", Action: "tab", Value: "about"}
	local := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
	remote := handle(t, rt, prx.CallUI, prx.Call{Page: "shop", State: server.State, Data: server.Data, Event: &e})

	if local.Send != nil || len(local.Needs) != 0 {
		t.Fatalf("a tab went to the server: %+v", local)
	}

	if string(local.Cells["root.0"]) != `"about"` {
		t.Fatalf("the gateway isn't told the tab: %v", local.Cells)
	}

	same(t, remote.Tree, bp.Tree())
}

func same(t *testing.T, want, got prx.Node) {
	t.Helper()

	a := mustJSON(t, want)
	b := mustJSON(t, got)

	if string(a) != string(b) {
		t.Fatalf("the trees differ:\nserver  %s\nbrowser %s", a, b)
	}
}

func TestADeferredSearchShowsTheOldResultsUntilTheNewArrive(t *testing.T) {
	rt := shopRuntime()
	server := handle(t, rt, prx.CallUI, prx.Call{Page: "shop"})

	pushed := make(chan prx.WorkerOut, 8)
	bp, _ := prx.StartPage(rt.App, prx.WorkerIn{Page: "shop", Cells: server.State, Data: server.Data}, func(o prx.WorkerOut) { pushed <- o })

	e := prx.Event{Key: "root/search", Action: "search", Values: map[string]string{"q": "an"}}
	typed := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})

	if len(typed.Needs) != 0 {
		t.Fatalf("typing waited for a read: %v", typed.Needs)
	}

	var caught prx.WorkerOut

	select {
	case caught = <-pushed:
	case <-time.After(2 * time.Second):
		t.Fatal("the deferred value never caught up")
	}

	if len(caught.Needs) != 1 || caught.Needs[0].Read != "fruits" {
		t.Fatalf("the caught-up search needs %v", caught.Needs)
	}

	// meanwhile the old results show, marked stale, the search untouched
	tree := bp.Tree()
	items, _ := prx.Find(&tree, "root/tabs/list/items")
	search, _ := prx.Find(&tree, "root/search")

	if !caught.Pending || items == nil || len(items.Children) != len(fruits) || !items.Props.Busy || search.Props.Busy {
		t.Fatalf("while the search reads, the results show as %+v", items)
	}

	n := caught.Needs[0]
	raw := mustJSON(t, []string{"banana"})
	got := bp.Handle(prx.WorkerIn{Op: prx.WorkerData, ID: n.ID, Value: raw})

	if got.Error != "" {
		t.Fatal(got.Error)
	}

	tree = bp.Tree()
	items, _ = prx.Find(&tree, "root/tabs/list/items")

	if items == nil || len(items.Children) != 1 || items.Props.Busy {
		t.Fatalf("the new results show as %+v", items)
	}
}

func TestADropShowsAtOnceAndComesBackWhenRefused(t *testing.T) {
	rt := shopRuntime()
	server := handle(t, rt, prx.CallUI, prx.Call{Page: "shop"})
	bp, _ := prx.StartPage(rt.App, prx.WorkerIn{Page: "shop", Cells: server.State, Data: server.Data}, nil)

	count := func() int {
		tree := bp.Tree()
		items, _ := prx.Find(&tree, "root/tabs/list/items")

		return len(items.Children)
	}

	e := prx.Event{Key: "root/tabs/list/items/apple/drop", Action: "drop", Value: "apple"}

	out := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
	if out.Send == nil || out.Send.Value != "apple" {
		t.Fatalf("the drop didn't go to the server: %+v", out)
	}

	if count() != len(fruits)-1 {
		t.Fatalf("the dropped row still shows: %d rows", count())
	}

	again := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
	if again.Send != nil {
		t.Fatal("a drop on its way was sent twice")
	}

	refused := bp.Handle(prx.WorkerIn{Op: prx.WorkerSettle, Action: "drop", Problem: new(prx.Plain("you may not"))})
	if refused.Problem == nil || count() != len(fruits) {
		t.Fatalf("the refused drop didn't come back: %d rows, %+v", count(), refused.Problem)
	}
}
