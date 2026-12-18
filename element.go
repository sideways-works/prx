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
// props it takes as properties, the events it sends, and the host's
// extension points it mounts at, with the access a viewer needs there.
// describe lists it in ui.elements and its mounts in ui.mounts.
type ElementDef struct {
	Tag    string
	Props  []string
	Events []string
	// Access is the access a viewer needs for the host to mount the
	// element at its points ([ElementDef.Needs]). In a page's tree the
	// page's own access holds.
	Access string
	Mounts []MountInfo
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

// Needs sets the access a viewer needs for the host to mount the element
// at its points. An element that mounts needs one.
func (d ElementDef) Needs(access string) ElementDef {
	d.Access = access

	return d
}

// Mount places the element at one of the host's extension points, as
// [PageDef.Mount] places a page: slot names a fixed slot, title the words
// its tab or heading shows, titles the same by language where they
// differ. The host passes the element, as props, the ones it declares
// that the point knows, and no other.
func (d ElementDef) Mount(point, slot, title string, titles map[string]string) ElementDef {
	d.Mounts = append(slices.Clone(d.Mounts), MountInfo{Point: point, Element: d.Tag, Slot: slot, Title: title, Titles: titles})

	return d
}

// ElementInfo is what describe says of one of the plugin's own elements.
type ElementInfo struct {
	Tag    string   `json:"tag"`
	Props  []string `json:"props,omitempty"`
	Events []string `json:"events,omitempty"`
	// Access is the access a viewer needs for the host to mount the
	// element at its points.
	Access string `json:"access,omitempty"`
}

// Info is the element as describe says it.
func (d ElementDef) Info() ElementInfo {
	return ElementInfo{Tag: d.Tag, Props: slices.Sorted(slices.Values(d.Props)), Events: slices.Sorted(slices.Values(d.Events)), Access: d.Access}
}

// MountInfos are the element's mounts as describe lists them in
// ui.mounts: each names the element and passes its props.
func (d ElementDef) MountInfos() []MountInfo {
	out := make([]MountInfo, 0, len(d.Mounts))

	for _, m := range d.Mounts {
		m.Element, m.Page, m.Asks = d.Tag, "", false
		m.Props = slices.Sorted(slices.Values(d.Props))
		out = append(out, m)
	}

	return out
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

// propName is a prop's name, set as a property: a word in lower camel
// case, or in lower snake case as a mount point's props are named.
var propName = regexp.MustCompile(`^[a-z][A-Za-z0-9_]{0,31}$`)

// accessName is an access's name as a manifest declares it: topic:action.
var accessName = regexp.MustCompile(`^[a-z-]+:[a-z-]+$`)

// pointName is a mount point's or a slot's name: lower-case words joined
// by dots, dashes or underscores, such as record.panel.
var pointName = regexp.MustCompile(`^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)*$`)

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
			return fmt.Errorf("%w: %s's prop %q: a word in lower camel or snake case, not a property of the DOM's", ErrElement, i.Tag, p)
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

	if i.Access != "" && !accessName.MatchString(i.Access) {
		return fmt.Errorf("%w: %s's access %q: written topic:action, lower-case letters and dashes", ErrElement, i.Tag, i.Access)
	}

	return nil
}

// CheckMount says whether m may mount the element i: at a point of the
// right form, with a title, passing the element's own props, the element
// needing an access to mount.
func (i ElementInfo) CheckMount(m MountInfo) error {
	switch {
	case m.Element != i.Tag || m.Page != "":
		return fmt.Errorf("%w: a mount of %s names %q, page %q", ErrElement, i.Tag, m.Element, m.Page)
	case i.Access == "":
		return fmt.Errorf("%w: %s mounts at %q: it needs an access (ElementDef.Needs)", ErrElement, i.Tag, m.Point)
	case !pointName.MatchString(m.Point) || len(m.Point) > 100:
		return fmt.Errorf("%w: %s mounts at %q: a point's name, lower-case words joined by dots", ErrElement, i.Tag, m.Point)
	case m.Slot != "" && (!pointName.MatchString(m.Slot) || len(m.Slot) > 100):
		return fmt.Errorf("%w: %s mounts in slot %q: a slot's name, lower-case words joined by dots", ErrElement, i.Tag, m.Slot)
	case strings.TrimSpace(m.Title) == "" || len(m.Title) > 200:
		return fmt.Errorf("%w: %s mounts at %s without a title of up to 200 bytes", ErrElement, i.Tag, m.Point)
	case !slices.Equal(m.Props, slices.Sorted(slices.Values(i.Props))):
		return fmt.Errorf("%w: %s mounts at %s passing %v: the element's props are %v", ErrElement, i.Tag, m.Point, m.Props, i.Props)
	}

	for lang, t := range m.Titles {
		if !language.MatchString(lang) || strings.TrimSpace(t) == "" || len(t) > 200 {
			return fmt.Errorf("%w: %s mounts at %s: its title in %q", ErrElement, i.Tag, m.Point, lang)
		}
	}

	return nil
}

// CheckElements says whether describe's elements may be plugin's: each
// one's tag in plugin's namespace, once, with props, events and access of
// the right form, and each mount of an element ([ElementInfo.CheckMount]) naming one
// it declares. A host refuses a plugin that fails it at install.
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

	for _, m := range d.Mounts {
		if m.Element == "" {
			continue
		}

		i := slices.IndexFunc(d.Elements, func(e ElementInfo) bool { return e.Tag == m.Element })
		if i < 0 {
			return fmt.Errorf("%w: a mount at %q names %q, which the plugin doesn't declare", ErrElement, m.Point, m.Element)
		}

		if err := d.Elements[i].CheckMount(m); err != nil {
			return err
		}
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
