package prx

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Element draws one of the plugin's own custom elements, tag, defined by
// its bundle's entry: what a description can't draw, such as an editor.
// fields are its props, each set as the element's property of that name:
// words, a plain value or a cell of the page's state, so the page's
// server state feeds them. label names it for a screen reader and stands
// for it in the terminal.
//
// To prx the element is an opaque leaf: it owns its DOM, its children and
// its shadow root. A patch changes its fields alone, set as properties on
// the same instance, or replaces or removes the whole node; its key keeps
// the instance across patches, with all the state it holds (a document,
// a cursor, an undo history). State comes up only through its events
// ([Node.OnElement]) into the page's cells, and goes down only as fields.
//
// The plugin declares the element and the props it takes ([ElementDef]),
// and an untrusted plugin's elements run in a sandboxed frame.
func Element(tag string, label Value, fields map[string]Value) Node {
	return el(TypeElement, Props{Name: tag, Text: new(label), Fields: maps.Clone(fields)})
}

// ElementEvent is what an element of the plugin's own sent: its event's
// name, such as dirty or change, and its value as JSON.
type ElementEvent struct {
	Name  string
	Value json.RawMessage
}

// OnElement runs fn with each event the element sends.
func OnElement[F func(ElementEvent) | func(ElementEvent) error](fn F) Handler {
	ev := func(in Input) ElementEvent {
		return ElementEvent{Name: in.Values[ElementEventName], Value: json.RawMessage(in.Value)}
	}

	switch f := any(fn).(type) {
	case func(ElementEvent):
		return Handler{id: slotChange, run: func(in Input) error { f(ev(in)); return nil }}
	case func(ElementEvent) error:
		return Handler{id: slotChange, run: func(in Input) error { return f(ev(in)) }}
	}

	return Handler{}
}

// OnElement sends the element's events to on ([OnElement]).
func (n Node) OnElement(on Handler) Node { return n.set(slotChange, on) }

// ElementEventName is the value of an element's event that names it; the
// event's Value is the JSON of its value.
const ElementEventName = "event"

// ElementDef declares one of the plugin's own elements: its tag, the
// props it takes as properties, and the events it sends. describe lists
// it in ui.elements.
type ElementDef struct {
	Tag    string
	Props  []string
	Events []string
}

// DefineElement declares the element tag, which takes props.
func DefineElement(tag string, props ...string) ElementDef {
	return ElementDef{Tag: tag, Props: props}
}

// Sends declares the events the element sends.
func (d ElementDef) Sends(events ...string) ElementDef {
	d.Events = append(slices.Clone(d.Events), events...)

	return d
}

// ElementInfo is what describe says of one of the plugin's own elements.
type ElementInfo struct {
	Tag    string   `json:"tag"`
	Props  []string `json:"props,omitempty"`
	Events []string `json:"events,omitempty"`
}

// Info is the element as describe says it.
func (d ElementDef) Info() ElementInfo {
	return ElementInfo{Tag: d.Tag, Props: slices.Sorted(slices.Values(d.Props)), Events: slices.Sorted(slices.Values(d.Events))}
}

// ErrElement is an element prx refuses.
var ErrElement = errors.New("prx: element")

// ReservedPrefixes begin tags a plugin's element never has: the host's
// look defines elements of these.
var ReservedPrefixes = []string{"piperun-"} //nolint:gochecknoglobals // a list to read

// customTag is a custom element's name a plugin may define: lower-case,
// with a dash, starting with a letter.
var customTag = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)

// specTags are names HTML keeps from custom elements.
var specTags = []string{"annotation-xml", "color-profile", "font-face", "font-face-src", "font-face-uri", "font-face-format", "font-face-name", "missing-glyph"} //nolint:gochecknoglobals // a list to read

// propName is a prop's name, set as a property: a word in lower camel case.
var propName = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,31}$`)

// eventName is an event's: lower-case words joined by dashes.
var eventName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// forbiddenProps are properties an element's prop may not set: what
// would reach the DOM's own content, events or prototype.
var forbiddenProps = []string{"innerHTML", "outerHTML", "innerText", "outerText", "textContent", "constructor", "prototype", "slot", "style", "className", "id", "hidden", "inert", "attributes", "shadowRoot"} //nolint:gochecknoglobals // a list to read

// CheckTag says whether tag may be an element of plugin's: a custom
// element's name, plugin's name and a dash before it, no reserved prefix.
// With plugin "" the namespace isn't checked.
func CheckTag(plugin, tag string) error {
	switch {
	case !customTag.MatchString(tag) || len(tag) > 100 || slices.Contains(specTags, tag):
		return fmt.Errorf("%w: %q: a custom element's name, lower-case with a dash", ErrElement, tag)
	case slices.ContainsFunc(ReservedPrefixes, func(p string) bool { return strings.HasPrefix(tag, p) }):
		return fmt.Errorf("%w: %q: no element of the host's look (%s)", ErrElement, tag, strings.Join(ReservedPrefixes, ", "))
	case plugin != "" && !strings.HasPrefix(tag, plugin+"-"):
		return fmt.Errorf("%w: %q: a plugin's element begins with its name, %s-", ErrElement, tag, plugin)
	}

	return nil
}

// Check says whether the element may be plugin's, as a host checks
// describe at install.
func (i ElementInfo) Check(plugin string) error {
	if err := CheckTag(plugin, i.Tag); err != nil {
		return err
	}

	for _, p := range i.Props {
		if !propName.MatchString(p) || slices.Contains(forbiddenProps, p) || strings.HasPrefix(p, "on") {
			return fmt.Errorf("%w: %s's prop %q: a word in lower camel case, not a property of the DOM's", ErrElement, i.Tag, p)
		}
	}

	for _, e := range i.Events {
		if !eventName.MatchString(e) {
			return fmt.Errorf("%w: %s's event %q: lower-case words joined by dashes", ErrElement, i.Tag, e)
		}
	}

	if len(i.Props) > 32 || len(slices.Compact(slices.Sorted(slices.Values(i.Props)))) != len(i.Props) {
		return fmt.Errorf("%w: %s: up to 32 props, each once", ErrElement, i.Tag)
	}

	return nil
}

// CheckElements says whether describe's elements may be plugin's: each
// one's tag in plugin's namespace, once, with props and events of the
// right form. A host refuses a plugin that fails it at install.
func (d Described) CheckElements(plugin string) error {
	seen := map[string]bool{}

	for _, e := range d.Elements {
		if err := e.Check(plugin); err != nil {
			return err
		}

		if seen[e.Tag] {
			return fmt.Errorf("%w: %s is declared twice", ErrElement, e.Tag)
		}

		seen[e.Tag] = true
	}

	if len(d.Elements) > 0 && d.Bundle == nil {
		return fmt.Errorf("%w: elements need a bundle that defines them", ErrElement)
	}

	return nil
}

// CheckTree says whether every element of the plugin's own in a tree is
// one describe declares, set with props it takes alone. A host checks it
// beside Validate before it keeps a tree.
func (d Described) CheckTree(n *Node) error {
	if n.Type == TypeElement {
		i := slices.IndexFunc(d.Elements, func(e ElementInfo) bool { return e.Tag == n.Props.Name })
		if i < 0 {
			return fmt.Errorf("%w: %q: the plugin declares no such element", ErrElement, n.Props.Name)
		}

		for f := range n.Props.Fields {
			if !slices.Contains(d.Elements[i].Props, f) {
				return fmt.Errorf("%w: %s takes no prop %q", ErrElement, n.Props.Name, f)
			}
		}
	}

	for i := range n.Children {
		if err := d.CheckTree(&n.Children[i]); err != nil {
			return err
		}
	}

	return nil
}
