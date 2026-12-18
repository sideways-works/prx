package plugin_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

var errNoRecords = errors.New("no records")

// quarantined says whether the viewer's tenant has anything quarantined:
// a fake, by the caller and the props it is handed.
func quarantined(ctx context.Context, props map[string]string) prx.Future[bool] {
	// prx:use-server
	switch props["repo"] {
	case "broken":
		return prx.Reject[bool](errNoRecords)
	case "panics":
		panic("the store went away")
	}

	return prx.Resolve(props["repo"] == "shop" && prx.UseDependency[Notifier](ctx) != nil)
}

func showsApp(*prx.Ctx) prx.Node {
	return prx.Pages(
		prx.Page("tests", "viewer", func(*prx.Ctx) prx.Node { return prx.Text(prx.Plain("tests")) }).
			Takes("repo").
			Mount("nav", "", "Flaky tests", nil).
			Shows(quarantined),
		prx.Page("note", "viewer", func(*prx.Ctx) prx.Node { return prx.None() }).Mount("build.panel", "", "Note", nil).Takes("repo"),
	)
}

// A page that asks says so in describe, on itself and on each of its
// mounts; one that doesn't stays as it was.
func TestDescribeSaysWhichPagesAsk(t *testing.T) {
	p, err := plugin.New(showsApp, plugin.Describe(map[string]any{"name": "flaky", "kind": "extension"}))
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

	asks := map[string]bool{}
	for _, pg := range d.UI.Pages {
		asks[pg.Name] = pg.Asks
	}

	mounts := map[string]bool{}
	for _, m := range d.UI.Mounts {
		mounts[m.Page] = m.Asks
	}

	want := map[string]bool{"tests": true, "note": false}
	for name, w := range want {
		if asks[name] != w || mounts[name] != w {
			t.Errorf("%s: page asks %v, mount asks %v; want %v", name, asks[name], mounts[name], w)
		}
	}
}

// The question runs as server code with the mount's props: what it
// answers, a page without one always shows, and a failure or panic is
// an error, never a yes.
func TestAPageAnswersWhetherItShows(t *testing.T) {
	k, err := plugin.NewKit(showsApp, nil, nil, plugin.Provide[Notifier](func() Notifier { return dbNotifier{} }))
	if err != nil {
		t.Fatal(err)
	}

	ann := prx.Caller{Subject: "ann", Role: "viewer"}

	for _, c := range []struct {
		page, repo string
		want       bool
	}{
		{"tests", "shop", true},
		{"tests", "docs", false},
		{"tests", "", false},
		{"note", "docs", true},
	} {
		got, err := k.Shows(t.Context(), c.page, ann, map[string]string{"repo": c.repo})
		if err != nil || got != c.want {
			t.Errorf("%s for %q: %v, %v; want %v", c.page, c.repo, got, err, c.want)
		}
	}

	for _, repo := range []string{"broken", "panics"} {
		if got, err := k.Shows(t.Context(), "tests", ann, map[string]string{"repo": repo}); err == nil {
			t.Errorf("%s answered %v without an error", repo, got)
		}
	}

	if _, err := k.Shows(t.Context(), "nowhere", ann, nil); err == nil {
		t.Error("a page that isn't there answered")
	}
}
