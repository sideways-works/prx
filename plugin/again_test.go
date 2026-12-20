package plugin_test

import (
	"encoding/json"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// stocked counts how often the stock read ran.
var stocked atomic.Int64 //nolint:gochecknoglobals // the test's count of reads

// stock is a read, whose answers are what a page holds between calls.
var stock = prx.Read("stock", "viewer", func(*prx.Query) (int64, error) { return stocked.Add(1), nil }) //nolint:staticcheck // a read's answer is what again drops

// againApp's page counts its bumps and shows how often it read the stock.
func againApp(*prx.Ctx) prx.Node {
	return prx.Pages(prx.Page("shelf", "viewer", func(c *prx.Ctx) prx.Node {
		bumps := prx.UseState(c, 0)
		r := prx.ReadNow(c, stock) //nolint:staticcheck // a read's answer is what again drops

		return prx.Stack(
			prx.Text(bumps).Keyed("bumps"),
			prx.Text(prx.Plain(strconv.FormatInt(r.Value(), 10))).Keyed("stock"),
			prx.Button(prx.Plain("Bump"), prx.OnClick(func() { bumps.Set(bumps.Get() + 1) })).Keyed("bump"),
		)
	}))
}

// A render again keeps the page's cells and reads anew; an event reads
// nothing the page holds.
func TestAgainRendersFromTheCellsAndReadsAnew(t *testing.T) {
	stocked.Store(0)

	k, err := plugin.NewKit(againApp, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	p, err := k.Open(t.Context(), "shelf", prx.Caller{Subject: "ann", Role: "viewer"}, "en", nil)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if _, err := p.Event(t.Context(), prx.Input{Key: "root/bump", Action: "@click"}); err != nil {
			t.Fatal(err)
		}
	}

	if n := stocked.Load(); n != 1 {
		t.Fatalf("the events read the stock again: %d reads", n)
	}

	a, err := p.Again(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	var bumps int
	if err := json.Unmarshal(p.State["root.0"], &bumps); err != nil || bumps != 2 {
		t.Errorf("after again the bumps are %s, want 2", p.State["root.0"])
	}

	if n := stocked.Load(); n != 2 {
		t.Errorf("again read the stock %d times in all, want 2", n)
	}

	if len(a.Tree.Children) != 3 || a.Tree.Children[1].Props.Text == nil || a.Tree.Children[1].Props.Text.Plain != "2" {
		t.Errorf("again's tree: %+v", a.Tree)
	}
}
