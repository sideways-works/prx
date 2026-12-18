package plugin_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

func propsApp(*prx.Ctx) prx.Node {
	return prx.Pages(
		prx.Page("tab", "viewer", func(c *prx.Ctx) prx.Node { return prx.Text(prx.Plain(c.Prop("repo") + "#" + c.Prop("build"))) }).
			Takes("repo", "build").
			Mount("build.tab", "", "Tab", nil).
			Mount("nav", "", "Tab", nil),
		prx.Page("home", "viewer", func(*prx.Ctx) prx.Node { return prx.Text(prx.Plain("home")) }).Mount("home.card", "", "Home", nil),
	)
}

// describe names the props each page takes, on the page and on each of
// its mounts; a page that takes none names none.
func TestDescribeNamesThePropsAPageTakes(t *testing.T) {
	p, err := plugin.New(propsApp, plugin.Describe(map[string]any{"name": "tabs", "kind": "extension"}))
	if err != nil {
		t.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		t.Fatal(err)
	}

	var d struct {
		UI prx.Described `json:"ui"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}

	if d.UI.Protocol != prx.Protocol {
		t.Errorf("protocol %d", d.UI.Protocol)
	}

	want := []string{"repo", "build"}
	if len(d.UI.Pages) != 2 || !slices.Equal(d.UI.Pages[0].Props, want) || d.UI.Pages[1].Props != nil {
		t.Errorf("pages: %+v", d.UI.Pages)
	}

	if len(d.UI.Mounts) != 3 || !slices.Equal(d.UI.Mounts[0].Props, want) || !slices.Equal(d.UI.Mounts[1].Props, want) || d.UI.Mounts[2].Props != nil {
		t.Errorf("mounts: %+v", d.UI.Mounts)
	}
}

// A call that carries a prop its page doesn't take is refused; new props
// the page takes render it anew.
func TestAPageTakesItsDeclaredPropsAlone(t *testing.T) {
	k, err := plugin.NewKit(propsApp, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	ann := prx.Caller{Subject: "ann", Role: "viewer"}

	if _, err := k.Open(t.Context(), "tab", ann, "en", map[string]string{"repo": "shop", "token": "x"}); !errors.Is(err, prx.ErrProp) {
		t.Fatalf("an undeclared prop: %v", err)
	}

	if _, err := k.Open(t.Context(), "home", ann, "en", map[string]string{"repo": "shop"}); !errors.Is(err, prx.ErrProp) {
		t.Fatalf("a prop on a page that takes none: %v", err)
	}

	if _, err := k.Shows(t.Context(), "home", ann, map[string]string{"repo": "shop"}); err == nil {
		t.Fatal("shows took an undeclared prop")
	}

	p, err := k.Open(t.Context(), "tab", ann, "en", map[string]string{"repo": "shop", "build": "7"})
	if err != nil {
		t.Fatal(err)
	}

	if v := p.Last.Tree.Props.Text; v == nil || v.Plain != "shop#7" {
		t.Fatalf("%+v", p.Last.Tree)
	}

	a, err := p.Props(t.Context(), map[string]string{"repo": "shop", "build": "8"})
	if err != nil || a.Tree.Props.Text == nil || a.Tree.Props.Text.Plain != "shop#8" {
		t.Fatalf("new props: %+v %v", a.Tree, err)
	}

	if _, err := p.Props(t.Context(), map[string]string{"pipeline": "ci"}); !errors.Is(err, prx.ErrProp) {
		t.Fatalf("new undeclared props: %v", err)
	}

	in, err := json.Marshal(prx.Call{Page: "home", Read: prx.ReadShows, Props: map[string]string{"repo": "shop"}})
	if err != nil {
		t.Fatal(err)
	}

	out, err := k.Plugin.Runtime.Handle(t.Context(), prx.CallRead, in, nil)
	if err != nil || !strings.Contains(string(out), `takes no props, not repo`) {
		t.Fatalf("a read with an undeclared prop: %s %v", out, err)
	}

	if _, err := k.Shows(t.Context(), "home", ann, nil); err != nil {
		t.Fatalf("shows without props: %v", err)
	}
}

// A prop's name is lower-case letters, digits and underscores, once.
func TestAPropsNameIsANameOnce(t *testing.T) {
	for _, props := range [][]string{{"Repo"}, {"repo-id"}, {"repo", "repo"}, {""}} {
		app := func(*prx.Ctx) prx.Node {
			return prx.Pages(prx.Page("p", "viewer", func(*prx.Ctx) prx.Node { return prx.None() }).Takes(props...))
		}

		p, err := plugin.New(app)
		if err == nil {
			_, err = p.Describe()
		}

		if !errors.Is(err, prx.ErrProp) {
			t.Errorf("%q: %v", props, err)
		}
	}
}
