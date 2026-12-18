package prx_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

func elementNode(tag string, fields map[string]prx.Value) prx.Node {
	n := prx.Element(tag, prx.Plain("Editor"), fields)
	n.Key = "root"

	return n
}

// An element is an opaque leaf on the wire: its tag and its fields,
// words, plain values or cells.
func TestAnElementCarriesItsTagAndFields(t *testing.T) {
	n := elementNode("acme-editor", map[string]prx.Value{"doc": {Cell: "root.0"}, "readOnly": prx.Plain(false)})

	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"k":"root","t":"element","p":{"text":{"v":"Editor"},"name":"acme-editor","fields":{"doc":{"cell":"root.0"},"readOnly":{"v":false}}}}`; string(raw) != want {
		t.Errorf("%s\nwant %s", raw, want)
	}

	if err := prx.Validate(&n); err != nil {
		t.Error(err)
	}
}

// Validate refuses an element that isn't a custom element's name, one of
// the host's look, one holding children, and fields elsewhere or of
// another form.
func TestValidateKeepsAnElementALeaf(t *testing.T) {
	child := elementNode("acme-editor", nil)
	child.Children = []prx.Node{{Key: "root/x", Type: prx.TypeText}}

	text := prx.Node{Key: "root", Type: prx.TypeText, Props: prx.Props{Fields: map[string]prx.Value{"a": prx.Plain(1)}}}

	for name, n := range map[string]prx.Node{
		"no dash":        elementNode("editor", nil),
		"upper case":     elementNode("Acme-Editor", nil),
		"the host's":     elementNode("piperun-button", nil),
		"reserved":       elementNode("font-face", nil),
		"children":       child,
		"fields on text": text,
		"a field's name": elementNode("acme-editor", map[string]prx.Value{"inner-html": prx.Plain(1)}),
		"a list":         elementNode("acme-editor", map[string]prx.Value{"doc": prx.Plain([]string{"a"})}),
	} {
		if err := prx.Validate(&n); err == nil {
			t.Errorf("%s: kept", name)
		}
	}

	embed := prx.Embed("piperun-graph", prx.Plain("Graph"), "{}")
	embed.Key = "root"

	if err := prx.Validate(&embed); err == nil {
		t.Error("an embed of the host's look: kept")
	}
}

// A plugin's elements begin with its name, and their props are no
// property of the DOM's own.
func TestAnElementIsInThePluginsNamespace(t *testing.T) {
	if err := prx.CheckTag("acme", "acme-editor"); err != nil {
		t.Error(err)
	}

	for _, tag := range []string{"other-editor", "acmeeditor", "acme", "piperun-acme-editor"} {
		if err := prx.CheckTag("acme", tag); !errors.Is(err, prx.ErrElement) {
			t.Errorf("%s: %v", tag, err)
		}
	}

	for _, props := range [][]string{{"innerHTML"}, {"onclick"}, {"style"}, {"doc", "doc"}, {"Doc"}, {"a-b"}} {
		if err := prx.DefineElement("acme-editor", props...).Info().Check("acme"); !errors.Is(err, prx.ErrElement) {
			t.Errorf("%v: %v", props, err)
		}
	}

	if err := prx.DefineElement("acme-editor").Sends("Change").Info().Check("acme"); !errors.Is(err, prx.ErrElement) {
		t.Errorf("an event's name: %v", err)
	}
}

// describe's elements are checked at install, and each tree against them.
func TestATreeHoldsTheDeclaredElementsAlone(t *testing.T) {
	d := prx.Described{
		Bundle:   &prx.BundleInfo{Entry: "web/main.js"},
		Elements: []prx.ElementInfo{prx.DefineElement("acme-editor", "doc", "readOnly").Sends("change").Info()},
	}

	if err := d.CheckElements("acme"); err != nil {
		t.Fatal(err)
	}

	for name, bad := range map[string]prx.Described{
		"no bundle":   {Elements: d.Elements},
		"twice":       {Bundle: d.Bundle, Elements: append(d.Elements, d.Elements[0])},
		"another's":   {Bundle: d.Bundle, Elements: []prx.ElementInfo{{Tag: "other-editor"}}},
		"host's look": {Bundle: d.Bundle, Elements: []prx.ElementInfo{{Tag: "piperun-editor"}}},
	} {
		if err := bad.CheckElements("acme"); !errors.Is(err, prx.ErrElement) {
			t.Errorf("%s: %v", name, err)
		}
	}

	ok := prx.Stack(elementNode("acme-editor", map[string]prx.Value{"doc": prx.Plain("x")}))
	if err := d.CheckTree(&ok); err != nil {
		t.Error(err)
	}

	for name, n := range map[string]prx.Node{
		"undeclared": prx.Stack(elementNode("acme-viewer", nil)),
		"a prop":     prx.Stack(elementNode("acme-editor", map[string]prx.Value{"theme": prx.Plain("dark")})),
	} {
		if err := d.CheckTree(&n); !errors.Is(err, prx.ErrElement) || !strings.Contains(err.Error(), "acme-") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An element mounts at a host's point as a page does: describe lists its
// mount beside the pages', naming the element and passing its props, and
// a page's mount reads as it did.
func TestAnElementMountsAtAPointWithItsAccess(t *testing.T) {
	def := prx.DefineElement("acme-panel", "repo", "repo_id").Needs("acme:read").Mount("repo.panel", "", "Panel", map[string]string{"de": "Tafel"})
	info, mounts := def.Info(), def.MountInfos()

	page, err := json.Marshal(prx.MountInfo{Point: "nav", Page: "home", Title: "Home"})
	if err != nil || string(page) != `{"point":"nav","page":"home","title":"Home"}` {
		t.Errorf("a page's mount is %s, %v", page, err)
	}

	el, err := json.Marshal(mounts)
	if err != nil || string(el) != `[{"point":"repo.panel","element":"acme-panel","title":"Panel","titles":{"de":"Tafel"},"props":["repo","repo_id"]}]` {
		t.Errorf("the element's mounts are %s, %v", el, err)
	}

	if info.Access != "acme:read" {
		t.Errorf("the element's access is %q", info.Access)
	}

	d := prx.Described{Bundle: &prx.BundleInfo{Entry: "web/main.js"}, Elements: []prx.ElementInfo{info}, Mounts: mounts}
	if err := d.CheckElements("acme"); err != nil {
		t.Fatal(err)
	}

	if got := mounts[0].Pass(map[string]string{"repo": "shop", "repo_id": "7", "pull": "3"}); len(got) != 2 || got["repo"] != "shop" || got["repo_id"] != "7" {
		t.Errorf("the mount passes %v", got)
	}

	at := func(change func(*prx.MountInfo)) []prx.MountInfo {
		m := mounts[0]
		change(&m)

		return []prx.MountInfo{m}
	}

	noAccess := info
	noAccess.Access = ""

	badAccess := info
	badAccess.Access = "Read"

	for name, bad := range map[string]prx.Described{
		"no access":      {Bundle: d.Bundle, Elements: []prx.ElementInfo{noAccess}, Mounts: mounts},
		"an access":      {Bundle: d.Bundle, Elements: []prx.ElementInfo{badAccess}, Mounts: mounts},
		"undeclared":     {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Element = "acme-other" })},
		"a page too":     {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Page = "home" })},
		"another prop":   {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Props = []string{"repo", "secret"} })},
		"a point":        {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Point = "Repo Panel" })},
		"a slot":         {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Slot = "../x" })},
		"no title":       {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Title = " " })},
		"a title's lang": {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Titles = map[string]string{"German": "Tafel"} })},
		"an empty title": {Bundle: d.Bundle, Elements: d.Elements, Mounts: at(func(m *prx.MountInfo) { m.Titles = map[string]string{"de": ""} })},
	} {
		if err := bad.CheckElements("acme"); !errors.Is(err, prx.ErrElement) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
