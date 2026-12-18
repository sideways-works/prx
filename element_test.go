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
