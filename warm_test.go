package prx_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sideways-works/prx"
)

// countFruits counts the fruits holding a letter.
var countFruits = prx.Read("fruit-count", "viewer", func(q *prx.Query) (int, error) {
	n := 0

	for _, f := range fruits {
		if strings.Contains(f, q.String(0)) {
			n++
		}
	}

	return n, nil
})

// shelf has a list tab and two that each read their own count, one a
// letter's chosen by the page.
func shelf(c *prx.Ctx) prx.Node {
	tab := prx.UseState(c, "list")
	letter := prx.UseState(c, "a")

	prx.OnEvent(c, func(e prx.Event) error {
		switch e.Action {
		case "tab":
			tab.Set(e.Value)
		case "letter":
			letter.Set(e.Value)
		}

		return nil
	})

	count := func(l string) prx.Node {
		r := prx.ReadNow(c, countFruits, l)
		if r.Loading() {
			return prx.Skeleton.Lines(1).Keyed("n")
		}

		return prx.Text(prx.Plain(strconv.Itoa(r.Value()))).Keyed("n")
	}

	tabs := []prx.Node{prx.Tab("list", prx.Plain("List"), prx.Text(prx.Plain("fruits")).Keyed("n"))}

	for _, t := range []string{"count", "e"} {
		var kids []prx.Node

		if tab.Get() == t {
			l := letter.Get()
			if t == "e" {
				l = "e"
			}

			kids = append(kids, count(l))
		}

		tabs = append(tabs, prx.Tab(t, prx.Plain(t), kids...))
	}

	return prx.Stack(prx.Para(prx.Text(prx.Plain("Shelf"))).Keyed("head"), prx.Tabs(prx.Plain(tab.Get()), "tab", tabs...).Keyed("tabs"))
}

// shelfPage is the shelf in the worker, with what it pushes.
type shelfPage struct {
	*prx.BrowserPage

	pushed chan prx.WorkerOut
}

func shelfStart(t *testing.T) (shelfPage, prx.Answer, prx.WorkerOut) {
	t.Helper()

	rt := &prx.Runtime{App: app(prx.Page("shelf", "viewer", shelf))}
	server := handle(t, rt, prx.CallUI, prx.Call{Page: "shelf"})

	pushed := make(chan prx.WorkerOut, 64)

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "shelf", Cells: server.State, Data: server.Data}, func(o prx.WorkerOut) { pushed <- o })
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	return shelfPage{bp, pushed}, server, out
}

// warmed are the reads the page pushes on its own until it goes quiet.
func (sp shelfPage) warmed() []prx.Need {
	var out []prx.Need

	for {
		select {
		case o := <-sp.pushed:
			out = append(out, o.Needs...)
		case <-time.After(200 * time.Millisecond):
			return out
		}
	}
}

// answer gives the worker the reads' answers together, as the page does
// with those that arrive while it is busy.
func answer(t *testing.T, bp shelfPage, needs []prx.Need) prx.WorkerOut {
	t.Helper()

	data := map[string]json.RawMessage{}

	for _, n := range needs {
		var letter string
		if err := json.Unmarshal(n.Args[0], &letter); err != nil {
			t.Fatal(err)
		}

		count := 0

		for _, f := range fruits {
			if strings.Contains(f, letter) {
				count++
			}
		}

		data[n.ID] = mustJSON(t, count)
	}

	out := bp.Handle(prx.WorkerIn{Op: prx.WorkerData, Data: data})
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	return out
}

func shown(t *testing.T, bp shelfPage, tab string) prx.Node {
	t.Helper()

	tree := bp.Tree()

	n, ok := prx.Find(&tree, "root/tabs/"+tab+"/n")
	if !ok {
		t.Fatalf("the %s tab shows nothing", tab)
	}

	return *n
}

func TestTheHiddenTabsReadsAreAskedForAtTakeoverAndASwitchNeedsNone(t *testing.T) {
	bp, server, out := shelfStart(t)

	// the page is as the server drew it, its state untouched
	same(t, server.Tree, *out.Tree)

	if len(out.Cells) != 0 || len(out.Needs) != 0 {
		t.Fatalf("the takeover changed %v and needs %v", out.Cells, out.Needs)
	}

	warmed := bp.warmed()

	ids := map[string]bool{}
	for _, n := range warmed {
		ids[n.ID] = true
	}

	if len(warmed) != 2 || !ids[`fruit-count["a"]`] || !ids[`fruit-count["e"]`] {
		t.Fatalf("the hidden tabs ask for %v", warmed)
	}

	if len(bp.Handle(prx.WorkerIn{Op: prx.WorkerCells}).Cells) != 0 {
		t.Fatal("looking at the hidden tabs changed the cells")
	}

	if got := answer(t, bp, warmed); len(got.Ops) != 0 || len(got.Needs) != 0 {
		t.Fatalf("the hidden tabs' answers changed what shows: %+v", got)
	}

	for _, tab := range []string{"count", "e", "list", "count"} {
		got := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &prx.Event{Key: "root/tabs", Action: "tab", Value: tab}})
		if len(got.Needs) != 0 || len(got.Ops) == 0 {
			t.Fatalf("a switch to %s needs %v and changes %d", tab, got.Needs, len(got.Ops))
		}
	}

	if n := shown(t, bp, "count"); n.Type != prx.TypeText || n.Props.Text.Plain != "4" {
		t.Fatalf("the count tab shows %+v", n)
	}
}

func TestATabWhoseReadIsOnItsWayKeepsTheOldTabStaleThenSwapsInOneStep(t *testing.T) {
	bp, _, _ := shelfStart(t)
	needs := bp.warmed()

	got := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &prx.Event{Key: "root/tabs", Action: "tab", Value: "count"}})
	if !got.Pending || len(got.Ops) != 1 || got.Ops[0].Key != "root/tabs/list" {
		t.Fatalf("while the count is read, the patch is %+v", got)
	}

	tree := bp.Tree()
	list, _ := prx.Find(&tree, "root/tabs/list")
	head, _ := prx.Find(&tree, "root/head")
	tabs, _ := prx.Find(&tree, "root/tabs")

	if !list.Props.Busy || head.Props.Busy || tabs.Props.Busy {
		t.Fatalf("stale: the list %v, the heading %v, the tabs %v", list.Props.Busy, head.Props.Busy, tabs.Props.Busy)
	}

	if n := shown(t, bp, "list"); n.Props.Text.Plain != "fruits" {
		t.Fatalf("meanwhile the list shows %+v", n)
	}

	got = answer(t, bp, needs)
	if got.Pending || len(got.Ops) == 0 {
		t.Fatalf("the answers end the switch with %+v", got)
	}

	if n := shown(t, bp, "count"); n.Type != prx.TypeText || n.Props.Text.Plain != "4" {
		t.Fatalf("the count tab shows %+v", n)
	}

	tree = bp.Tree()
	if list, _ := prx.Find(&tree, "root/tabs/list"); list.Props.Busy {
		t.Fatal("the list tab stays stale")
	}
}

func TestAWriteForgetsTheAnswersNoTabShows(t *testing.T) {
	bp, _, _ := shelfStart(t)
	answer(t, bp, bp.warmed())
	bp.warmed()

	// they are asked for anew
	bp.Handle(prx.WorkerIn{Op: prx.WorkerSettle, Action: "drop"})

	if got := bp.warmed(); len(got) != 2 {
		t.Fatalf("after a write, the hidden tabs read %v", got)
	}
}

func TestTheHiddenTabsFollowThePagesState(t *testing.T) {
	bp, _, _ := shelfStart(t)
	answer(t, bp, bp.warmed())
	bp.warmed()

	bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &prx.Event{Key: "root/tabs", Action: "letter", Value: "r"}})

	if got := bp.warmed(); len(got) != 1 || got[0].ID != `fruit-count["r"]` {
		t.Fatalf("a new letter asks for %v", got)
	}
}

func TestAnyEventKeepsTheOldContentStaleWhileItReads(t *testing.T) {
	bp, _, _ := shelfStart(t)
	answer(t, bp, bp.warmed())
	bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &prx.Event{Key: "root/tabs", Action: "tab", Value: "count"}})

	got := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &prx.Event{Key: "root/tabs", Action: "letter", Value: "r"}})
	if !got.Pending || len(got.Ops) != 1 || got.Ops[0].Key != "root/tabs/count" || len(got.Needs) != 1 {
		t.Fatalf("a new letter patches %+v and needs %v", got.Ops, got.Needs)
	}

	if n := shown(t, bp, "count"); n.Type != prx.TypeText || n.Props.Text.Plain != "4" {
		t.Fatalf("while it reads, the count tab shows %+v", n)
	}
}

// bulky reads a long word, as long as it is asked to be.
var bulky = prx.Read("bulky", "viewer", func(q *prx.Query) (string, error) { return strings.Repeat("x", q.Int(0)), nil })

// many has a hidden tab that reads a hundred things at once, and one that
// reads them one after another.
func many(c *prx.Ctx) prx.Node {
	tab := prx.UseState(c, "home")

	prx.OnEvent(c, func(e prx.Event) error {
		tab.Set(e.Value)

		return nil
	})

	var kids []prx.Node

	switch tab.Get() {
	case "wide":
		for i := range 100 {
			prx.ReadNow(c, bulky, i)
		}
	case "deep":
		for i := 600; ; i++ {
			if r := prx.ReadNow(c, bulky, i); r.Loading() {
				break
			}
		}
	}

	return prx.Stack(prx.Tabs(prx.Plain(tab.Get()), "tab",
		prx.Tab("home", prx.Plain("Home"), append(kids, prx.Text(prx.Plain("home")).Keyed("n"))...),
		prx.Tab("wide", prx.Plain("Wide")), prx.Tab("deep", prx.Plain("Deep"))).Keyed("tabs"))
}

func manyStart(t *testing.T, page prx.PageDef) shelfPage {
	t.Helper()

	rt := &prx.Runtime{App: app(page)}
	server := handle(t, rt, prx.CallUI, prx.Call{Page: page.Name})
	pushed := make(chan prx.WorkerOut, 64)

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: page.Name, Cells: server.State, Data: server.Data}, func(o prx.WorkerOut) { pushed <- o })
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	return shelfPage{bp, pushed}
}

func TestReadingAheadStaysWithinItsBudgetHoweverMuchATabReads(t *testing.T) {
	bp := manyStart(t, prx.Page("many", "viewer", many))

	// at most PrefetchReads of the wide tab's hundred, and the deep tab's first
	got := bp.warmed()
	if len(got) != prx.PrefetchReads+1 {
		t.Fatalf("read ahead %d", len(got))
	}

	small := manyStart(t, prx.Page("many", "viewer", many).Prefetch(5, 1000))

	got = small.warmed()
	if len(got) != 6 {
		t.Fatalf("with a budget of 5, read ahead %d", len(got))
	}

	// the deep tab reads one after another until its answers pass 1000 bytes
	asked := 0

	for range 10 {
		if len(got) == 0 {
			break
		}

		data := map[string]json.RawMessage{}

		for _, n := range got {
			data[n.ID] = mustJSON(t, "")

			if n.Args[0][0] == '6' {
				asked++
				data[n.ID] = mustJSON(t, strings.Repeat("x", 600))
			}
		}

		small.Handle(prx.WorkerIn{Op: prx.WorkerData, Data: data})
		got = small.warmed()
	}

	if asked != 2 {
		t.Fatalf("the deep tab read ahead %d", asked)
	}
}

// byLetter counts the fruits holding the letter its address names, the
// letter kept in its state as a page opened there.
func byLetter(c *prx.Ctx) prx.Node {
	letter := prx.UseState(c, c.Prop("l"))
	r := prx.ReadNow(c, countFruits, letter.Get())

	n := prx.Text(prx.Plain(strconv.Itoa(r.Value()))).Keyed("n")
	if r.Loading() {
		n = prx.Skeleton.Lines(1).Keyed("n")
	}

	return prx.Stack(prx.Para(prx.Text(prx.Plain("Letters"))).Keyed("head"), prx.Stack(n).Keyed("count"))
}

func TestANewAddressRendersInTheWorkerAndDimsOnlyWhatItChanges(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("letters", "viewer", byLetter).Takes("l"))}
	props := map[string]string{"l": "a"}
	server := handle(t, rt, prx.CallUI, prx.Call{Page: "letters", Props: props})

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "letters", Env: prx.Env{Props: props}, Cells: server.State, Data: server.Data}, nil)
	if out.Error != "" {
		t.Fatal(out.Error)
	}

	got := bp.Handle(prx.WorkerIn{Op: prx.WorkerProps, Env: prx.Env{Props: map[string]string{"l": "e"}}})
	if !got.Pending || len(got.Needs) != 1 || got.Needs[0].ID != `fruit-count["e"]` {
		t.Fatalf("a new address patches %+v and needs %v", got.Ops, got.Needs)
	}

	tree := bp.Tree()
	count, _ := prx.Find(&tree, "root/count")
	head, _ := prx.Find(&tree, "root/head")

	if !count.Props.Busy || head.Props.Busy {
		t.Fatalf("stale: the count %v, the heading %v", count.Props.Busy, head.Props.Busy)
	}

	if n, _ := prx.Find(&tree, "root/count/n"); n.Props.Text.Plain != "4" {
		t.Fatalf("meanwhile the count shows %+v", n)
	}

	shelf := shelfPage{BrowserPage: bp}
	if got = answer(t, shelf, got.Needs); got.Pending || string(got.Cells["root.0"]) != `"e"` {
		t.Fatalf("the answer ends the change with %+v", got)
	}

	tree = bp.Tree()
	if n, _ := prx.Find(&tree, "root/count/n"); n.Props.Text.Plain != strconv.Itoa(len(fruitsWith("e"))) {
		t.Fatalf("the new address's count shows %+v", n)
	}
}

func fruitsWith(l string) []string {
	var out []string

	for _, f := range fruits {
		if strings.Contains(f, l) {
			out = append(out, f)
		}
	}

	return out
}
