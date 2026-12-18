package plugin_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

func withPage(*prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Pages(prx.Page("home", "acme:read", func(*prx.Ctx) prx.Node {
		// prx:use-client
		return prx.Heading(prx.Plain("Home"))
	}).Mount("nav", "", "Home", nil))
}

// describe lists an element's mounts in ui.mounts after the pages', and
// the access it needs in ui.elements.
func TestDescribeListsAnElementsMounts(t *testing.T) {
	p, err := plugin.New(withPage,
		plugin.Bundle("web/main.js"),
		plugin.Elements(prx.DefineElement("acme-panel", "repo", "path").Needs("acme:read").Mount("file.panel", "", "Panel", nil)),
	)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"mounts":[{"point":"nav","page":"home","title":"Home"},{"point":"file.panel","element":"acme-panel","title":"Panel","props":["path","repo"]}]`,
		`"elements":[{"tag":"acme-panel","props":["path","repo"],"access":"acme:read"}]`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("describe lacks %s:\n%s", want, raw)
		}
	}

	var d struct {
		UI prx.Described `json:"ui"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}

	if err := d.UI.CheckElements("acme"); err != nil {
		t.Error(err)
	}
}

// An element that mounts without an access, with one of another form, at
// a point that's no name or without a title is refused.
func TestAnElementsMountIsChecked(t *testing.T) {
	el := prx.DefineElement("acme-panel", "repo")

	for name, def := range map[string]prx.ElementDef{
		"no access": el.Mount("file.panel", "", "Panel", nil),
		"an access": el.Needs("read").Mount("file.panel", "", "Panel", nil),
		"a point":   el.Needs("acme:read").Mount("", "", "Panel", nil),
		"a title":   el.Needs("acme:read").Mount("file.panel", "", "", nil),
	} {
		if _, err := plugin.New(withPage, plugin.Elements(def)); !errors.Is(err, prx.ErrElement) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
