package plugin_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sideways-works/piperun/prx"
	"github.com/sideways-works/piperun/prx/plugin"
)

// A plugin whose pages embed elements of its own ships their module in
// describe's ui beside the pages, which the pages' own fields never lose.
func TestDescribeKeepsTheModuleBesideThePages(t *testing.T) {
	base := map[string]any{"name": "plans", "kind": "extension", "ui": map[string]any{"module": "customElements.define('x-y', class extends HTMLElement {})", "pages": "not these"}}

	p, err := plugin.New(empty, plugin.Describe(base))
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
			Pages  []prx.PageInfo `json:"pages"`
		} `json:"ui"`
	}

	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}

	if d.Name != "plans" || d.UI.Module == "" || len(d.UI.Pages) != 1 || d.UI.Pages[0].Name != "p" {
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

// shout is a server function: a test calls it plainly, as its source is.
func shout(ctx context.Context, n int) prx.Future[string] {
	// piperun:use-server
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
