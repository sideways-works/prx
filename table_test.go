package prx_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/sideways-works/piperun/prx"
)

// versions is a paged data table whose rows are ticked, all at once from
// its head, and each opened in a dialog from its row's button.
func versions(c *prx.Ctx) prx.Node {
	page := prx.UseState(c, 1)
	picked := prx.UseState[[]string](c, nil)
	asked := prx.UseState(c, "")

	const per, count = 10, 45

	at := page.Get()
	shown := []string{}

	for i := (at-1)*per + 1; i <= min(at*per, count); i++ {
		shown = append(shown, "v"+strconv.Itoa(i))
	}

	prx.OnEvent(c, func(e prx.Event) error {
		switch e.Action {
		case "page":
			if n, err := strconv.Atoi(e.Value); err == nil {
				page.Set(n)
			}
		case "pick":
			l := slices.Clone(picked.Get())
			if i := slices.Index(l, e.Value); i >= 0 {
				l = slices.Delete(l, i, i+1)
			} else {
				l = append(l, e.Value)
			}

			picked.Set(l)
		case "all":
			if all(shown, picked.Get()) {
				picked.Set(nil)
			} else {
				picked.Set(shown)
			}
		case "ask":
			asked.Set(e.Value)
		case "cancel":
			asked.Set("")
		}

		return nil
	})

	rows := make([]prx.Node, 0, len(shown))

	for _, v := range shown {
		check := prx.Check("pick", v, prx.Plain("Select "+v))
		if slices.Contains(picked.Get(), v) {
			check = check.Current()
		}

		more := prx.Button(prx.Plain("More for "+v), "ask").Arg(v)
		more.Props.Tone, more.Props.Icon = "icon", "more"

		rows = append(rows, prx.DataRow(check.Keyed("pick"), prx.Text(prx.Plain(v)).Keyed("name"), more.Keyed("more")).Keyed(v))
	}

	table := prx.Data(prx.Plain("Versions"), []prx.Head{prx.Col(prx.Plain("Version")), prx.QuietCol(prx.Plain("Actions"))}, rows...).
		Paged(prx.Plain(at), prx.Plain((count+per-1)/per), prx.Named("page")).
		Selecting(prx.Named("all"), all(shown, picked.Get()))

	kids := []prx.Node{prx.Text(prx.Plain(strconv.Itoa(len(picked.Get())) + " selected")).Keyed("picked"), table.Keyed("table")}
	if asked.Get() != "" {
		kids = append(kids, prx.Dialog(prx.Plain("Remove "+asked.Get()+"?"), prx.Plain(true), "cancel", prx.Text(prx.Plain("Why")).Keyed("why")).Keyed("confirm"))
	}

	return prx.Stack(kids...)
}

func all(shown, picked []string) bool {
	return len(shown) > 0 && !slices.ContainsFunc(shown, func(v string) bool { return !slices.Contains(picked, v) })
}

// A table that pages and selects keeps its page and its head's box apart.
func TestASelectingTableKeepsItsPage(t *testing.T) {
	n := prx.Data(prx.Plain("Versions"), nil).Paged(prx.Plain(3), prx.Plain(5), prx.Named("page")).Selecting(prx.Named("all"), true)

	if n.Props.Value == nil || n.Props.Value.Plain != 3 || !n.Props.Current || n.Props.Select != "all" {
		t.Fatalf("the table holds page %+v, all ticked %v", n.Props.Value, n.Props.Current)
	}
}

// In the worker, a table's rows tick one by one and all at once, its
// row's button opens a dialog, and it pages forward and back, each event
// after the first as the first, the server agreeing on every tree.
func TestATableSelectsPagesAndOpensRowsInTheBrowser(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("versions", "viewer", versions))}
	server := handle(t, rt, prx.CallUI, prx.Call{Page: "versions"})

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "versions", Cells: server.State}, nil)
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	state := server.State
	step := func(e prx.Event) prx.Node {
		t.Helper()

		got := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
		if got.Error != "" || got.Send != nil || got.Problem != nil {
			t.Fatalf("%s went %+v", e.Action, got)
		}

		remote := handle(t, rt, prx.CallUI, prx.Call{Page: "versions", State: state, Event: &e})
		state = remote.State
		tree := bp.Tree()
		same(t, remote.Tree, tree)

		return tree
	}

	find := func(tree prx.Node, key string) *prx.Node {
		t.Helper()

		n, _ := prx.Find(&tree, key)
		if n == nil {
			t.Fatalf("no %s", key)
		}

		return n
	}

	text := func(n *prx.Node) any { return n.Props.Text.Plain }

	tree := step(prx.Event{Key: "root/table/v2/pick", Action: "pick", Value: "v2"})
	if !find(tree, "root/table/v2/pick").Props.Current || text(find(tree, "root/picked")) != "1 selected" {
		t.Fatal("a ticked row shows unticked")
	}

	tree = step(prx.Event{Key: "root/table/v3/pick", Action: "pick", Value: "v3"})
	if text(find(tree, "root/picked")) != "2 selected" || find(tree, "root/table").Props.Current {
		t.Fatal("a second tick isn't taken")
	}

	tree = step(prx.Event{Key: "root/table", Action: "all"})
	if !find(tree, "root/table").Props.Current || text(find(tree, "root/picked")) != "10 selected" {
		t.Fatal("the head's box doesn't tick every row")
	}

	tree = step(prx.Event{Key: "root/table/v4/more", Action: "ask", Value: "v4"})
	if text(find(tree, "root/confirm")) != "Remove v4?" {
		t.Fatal("the row's button opens nothing")
	}

	step(prx.Event{Key: "root/confirm", Action: "cancel"})

	for want := 2; want <= 4; want++ {
		tree = step(prx.Event{Key: "root/table", Action: "page", Value: strconv.Itoa(want)})
		if got := find(tree, "root/table").Props.Value.Plain; got != want {
			t.Fatalf("Next shows page %v, not %d", got, want)
		}
	}

	tree = step(prx.Event{Key: "root/table", Action: "page", Value: "3"})
	if got := find(tree, "root/table").Props.Value.Plain; got != 3 {
		t.Fatalf("Previous shows page %v", got)
	}

	if find(tree, "root/table").Props.Current {
		t.Fatal("another page's rows show all ticked")
	}

	tree = step(prx.Event{Key: "root/table/v25/pick", Action: "pick", Value: "v25"})
	if !find(tree, "root/table/v25/pick").Props.Current {
		t.Fatal("a tick after paging isn't taken")
	}
}
