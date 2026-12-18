package plugin_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// A plugin whose pages embed elements of its own names their module's
// path in describe's ui, beside the pages, which a base ui never loses.
func TestDescribeNamesTheModulesPathBesideThePages(t *testing.T) {
	base := map[string]any{"name": "plans", "kind": "extension", "ui": map[string]any{"pages": "not these", "theme": "kept"}}

	p, err := plugin.New(empty, plugin.Describe(base), plugin.Module("web/plans.js"))
	if err != nil {
		t.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		t.Fatal(err)
	}

	var d struct {
		Name string `json:"name"`
		UI   struct {
			Module string         `json:"module"`
			Theme  string         `json:"theme"`
			Pages  []prx.PageInfo `json:"pages"`
		} `json:"ui"`
	}

	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}

	if d.Name != "plans" || d.UI.Module != "web/plans.js" || d.UI.Theme != "kept" || len(d.UI.Pages) != 1 || d.UI.Pages[0].Name != "p" {
		t.Errorf("%s", raw)
	}

	bad, err := plugin.New(empty, plugin.Describe(map[string]any{"ui": "a string"}))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := bad.Describe(); err == nil {
		t.Error("a ui that isn't an object is taken")
	}
}

// A module is a path inside the release, set with plugin.Module alone: an
// inline source, or a path out of the release, is refused.
func TestAModuleIsNoInlineSource(t *testing.T) {
	inline := map[string]any{"ui": map[string]any{"module": "customElements.define('x-y', class extends HTMLElement {})"}}

	p, err := plugin.New(empty, plugin.Describe(inline))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.Describe(); !errors.Is(err, prx.ErrModule) {
		t.Errorf("an inline module: %v", err)
	}

	for _, path := range []string{"../web/plans.js", "/web/plans.js", "web/plans.css"} {
		if _, err := plugin.New(empty, plugin.Module(path)); !errors.Is(err, prx.ErrModule) {
			t.Errorf("%q: %v", path, err)
		}
	}
}

// shout is a server function: a test calls it plainly, as its source is.
func shout(ctx context.Context, n int) prx.Future[string] {
	// prx:use-server
	return prx.Resolve(prx.UseDependency[Notifier](ctx).Notify(n))
}

// A kit runs the source no plugin build wrapped, so a server function a
// page calls is a plain call: what it asks of UseDependency is served.
func TestAKitServesDependenciesToPlainServerFunctions(t *testing.T) {
	app := func(*prx.Ctx) prx.Node {
		return prx.Pages(prx.Page("p", "viewer", func(c *prx.Ctx) prx.Node { return prx.Text(prx.Plain(shout(c, 3).Value())) }))
	}

	k, err := plugin.NewKit(app, nil, nil, plugin.Provide[Notifier](func() Notifier { return dbNotifier{} }))
	if err != nil {
		t.Fatal(err)
	}

	p, err := k.Open(t.Context(), "p", prx.Caller{Subject: "ann", Role: "viewer"}, "en", nil)
	if err != nil {
		t.Fatal(err)
	}

	if v := p.Last.Tree.Props.Text; v == nil || v.Plain != "!!!" {
		t.Errorf("%+v", p.Last.Tree)
	}
}

func TestAnEmbedNamesItsElementAndItsData(t *testing.T) {
	n := prx.Embed("plans-graph", prx.T("graph"), `{"nodes":[]}`)

	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}

	if string(raw) != `{"k":"","t":"embed","p":{"text":{"key":"graph"},"name":"plans-graph","value":{"v":"{\"nodes\":[]}"}}}` {
		t.Errorf("%s", raw)
	}
}
