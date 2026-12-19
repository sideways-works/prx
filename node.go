package prx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// Type is an element of the vocabulary the host draws.
type Type string

// The elements.
const (
	TypeStack    Type = "stack"
	TypeRow      Type = "row"
	TypeGrid     Type = "grid"
	TypeSection  Type = "section"
	TypeHeading  Type = "heading"
	TypeText     Type = "text"
	TypeLink     Type = "link"
	TypeButton   Type = "button"
	TypeForm     Type = "form"
	TypeField    Type = "field"
	TypeSelect   Type = "select"
	TypeCheckbox Type = "checkbox"
	TypeTable    Type = "table"
	TypeTableRow Type = "table-row"
	TypeStatus   Type = "status"
	TypeChart    Type = "chart"
	TypeEmpty    Type = "empty"
	TypeLoading  Type = "loading"
	TypeDialog   Type = "dialog"
	TypeTabs     Type = "tabs"
	TypeTab      Type = "tab"
	TypeList     Type = "list"
	TypeItem     Type = "item"
	TypeImage    Type = "image"
	TypeDownload Type = "download"
	TypeLogo     Type = "logo"
	TypeShell    Type = "shell"
	TypeSideNav  Type = "sidenav"
	TypeNavGroup Type = "navgroup"
	TypeNavItem  Type = "navitem"
	TypePara     Type = "para"
	TypeTiles    Type = "tiles"
	TypeTile     Type = "tile"
	TypeFilters  Type = "filters"
	TypeSegments Type = "segments"
	TypeData     Type = "data"
	TypeDataRow  Type = "data-row"
	TypeCard     Type = "card"
	TypeCheck    Type = "check"
	TypeTag      Type = "tag"
	TypeCommand  Type = "command"
	TypeCopy     Type = "copy"
	TypeCrumbs   Type = "crumbs"
	TypeHeader   Type = "header"
	TypeFacts    Type = "facts"
	TypeFact     Type = "fact"
	TypeMarkdown Type = "markdown"
	TypeRadios   Type = "radios"
	TypeCallout  Type = "callout"
	TypePanel    Type = "panel"
	TypeSplit    Type = "split"
	TypePills    Type = "pills"
	TypeGlyph    Type = "glyph"
	TypeTitle    Type = "title"
	TypeName     Type = "name"
	TypeChips    Type = "chips"
	TypeSkeleton Type = "skeleton"
	TypeSpark    Type = "spark"
	TypeBars     Type = "bars"
	TypeBar      Type = "bar"
	TypeEmbed    Type = "embed"
	TypeMeter    Type = "meter"
	TypeElement  Type = "element"
)

// Types are every element the host draws.
var Types = []Type{
	TypeStack, TypeRow, TypeGrid, TypeSection, TypeHeading, TypeText, TypeLink, TypeButton,
	TypeForm, TypeField, TypeSelect, TypeCheckbox, TypeTable, TypeTableRow, TypeStatus,
	TypeChart, TypeEmpty, TypeLoading, TypeDialog, TypeTabs, TypeTab, TypeList, TypeItem, TypeImage,
	TypeDownload, TypeLogo, TypeShell, TypeSideNav, TypeNavGroup, TypeNavItem, TypePara, TypeTiles, TypeTile,
	TypeFilters, TypeSegments, TypeData, TypeDataRow, TypeCard, TypeCheck, TypeTag, TypeCommand, TypeCopy,
	TypeCrumbs, TypeHeader, TypeFacts, TypeFact, TypeMarkdown, TypeRadios, TypeCallout, TypePanel, TypeSplit,
	TypePills, TypeGlyph, TypeTitle, TypeName, TypeChips, TypeSkeleton, TypeSpark, TypeBars, TypeBar,
	TypeEmbed, TypeMeter, TypeElement,
}

// Node is one element of a tree. Its key is stable across renders: an
// explicit one ([Node.Keyed]) is unique among its siblings, and the host
// prefixes it with its parents' keys; an element without one is keyed by
// its place.
type Node struct {
	Key      string `json:"k"`
	Type     Type   `json:"t"`
	Props    Props  `json:"p,omitzero"`
	Children []Node `json:"c,omitempty"`

	// owner is the component a Mount rendered, which takes its events;
	// waiting marks a tree whose data is on its way.
	owner   string
	waiting bool
	// on and sel are the element's handlers: its own event's, and a data
	// table's select-all box's.
	on, sel *Handler
	// pages are an app's pages, on the node Pages answers.
	pages []PageDef
}

// Props are an element's settings; each element reads the ones it names.
type Props struct {
	// Text is a heading's, text's, link's, button's, chip's or state's
	// words, or a control's, section's, dialog's or tab's label.
	Text *Value `json:"text,omitempty"`
	// Hint is a field's help or an empty state's detail.
	Hint *Value `json:"hint,omitempty"`
	// Level is a heading's, 2 to 4.
	Level int `json:"level,omitempty"`
	// Tone is a text's (muted, strong, mono) or a button's (primary, danger).
	Tone string `json:"tone,omitempty"`
	// Status is a chip's state: passed, failed, running and the others
	// the host shows its states in.
	Status string `json:"status,omitempty"`
	// Href is a link's, a download's or an image's: a path in the host or an
	// https address.
	Href string `json:"href,omitempty"`
	// On is the action an interaction sends: a button's click, a form's
	// submit, a table's page, a tab's choice, a dialog's close. A
	// callback's is its slot ("@click"), which with the element's key names
	// it in both runtimes.
	On string `json:"on,omitempty"`
	// Server says which of the element's actions run a server function, and
	// the access each requires beyond the page's: the host checks it
	// before the event reaches the plugin.
	Server map[string]string `json:"server,omitempty"`
	// Arg goes with a button's action, as the event's value.
	Arg string `json:"arg,omitempty"`
	// Submit makes a button send its form.
	Submit bool `json:"submit,omitempty"`
	// Name is a form control's, or the plugin whose logo a logo shows.
	Name string `json:"name,omitempty"`
	// Value is a control's value, the chosen tab, whether a dialog is
	// open or a table's or a list's page (from 1).
	Value *Value `json:"value,omitempty"`
	// Input is a field's kind: text (the default), number, multiline,
	// markdown or search.
	Input string `json:"input,omitempty"`
	// Required marks a control a form can't be sent without.
	Required bool `json:"required,omitempty"`
	// Options are a select's.
	Options []Option `json:"options,omitempty"`
	// Columns are a table's headers.
	Columns []Value `json:"columns,omitempty"`
	// Pages is a table's or a list's number of pages.
	Pages *Value `json:"pages,omitempty"`
	// Cols is a grid's number of columns on a wide screen.
	Cols int `json:"cols,omitempty"`
	// Unit is how a chart's values read: count (the default), percent,
	// bytes or seconds.
	Unit string `json:"unit,omitempty"`
	// Series are a chart's lines.
	Series []Series `json:"series,omitempty"`
	// Placeholder is a field's example, shown while it is empty, or the
	// label of a selecting table's head box.
	Placeholder *Value `json:"placeholder,omitempty"`
	// Count is a navigation item's, a tab's or a title's number.
	Count *Value `json:"count,omitempty"`
	// Short is a navigation item's words where room is scarce, on a phone.
	Short *Value `json:"short,omitempty"`
	// Current marks the navigation item of the page shown, a check that
	// is ticked, or a data table whose rows are all ticked.
	Current bool `json:"current,omitempty"`
	// Disabled marks a check, or a choice, that can't be used.
	Disabled bool `json:"disabled,omitempty"`
	// Size is a logo's or a glyph's size in rem.
	Size float64 `json:"size,omitempty"`
	// Icon is the glyph a glyph, a button or a download shows.
	Icon string `json:"icon,omitempty"`
	// Heads are a data table's columns.
	Heads []Head `json:"heads,omitempty"`
	// Select is the action a data table's select-all box sends, which
	// adds a column of boxes; Current says whether every row is ticked.
	Select string `json:"select,omitempty"`
	// Look are words from [Looks] that style an element's words.
	Look []string `json:"look,omitempty"`
	// Space is the room above an element, from [Spaces].
	Space string `json:"space,omitempty"`
	// Busy marks content whose new answer is on its way: it dims after a
	// moment.
	Busy bool `json:"busy,omitempty"`
	// Shape is a skeleton's: rows, lines or block, Cols of them.
	Shape string `json:"shape,omitempty"`
	// Start is where a bar begins on its chart's scale; Parts are its
	// stretches, side by side from there.
	Start float64 `json:"start,omitempty"`
	Parts []Part  `json:"parts,omitempty"`
	// Fill of Of is how much of its whole a meter shows.
	Fill float64 `json:"fill,omitempty"`
	Of   float64 `json:"of,omitempty"`
	// Fields are an element's props ([Element]), by name, each set as the
	// element's property.
	Fields map[string]Value `json:"fields,omitempty"`
}

// Part is a stretch of a bar: its kind, one its chart's legend names, and
// how long it is on the chart's scale.
type Part struct {
	Kind  string  `json:"kind"`
	Value float64 `json:"value"`
}

// Head is one column of a data table: its label, whether its values line
// up at the end, and whether the label is for screen readers alone.
type Head struct {
	Label Value `json:"label"`
	End   bool  `json:"end,omitempty"`
	Quiet bool  `json:"quiet,omitempty"`
}

// Option is one of a select's choices.
type Option struct {
	Value string `json:"value"`
	Label Value  `json:"label"`
	// Hint explains a choice of radios.
	Hint *Value `json:"hint,omitempty"`
}

// Series is one line of a chart: values at times in Unix seconds.
type Series struct {
	Label Value     `json:"label"`
	X     []float64 `json:"x"`
	Y     []float64 `json:"y"`
}

// Value is words or a value an element shows: a translation key with
// arguments, a plain value, or a cell of the component's state.
type Value struct {
	// Key is a translation key from the extension's locale files.
	Key string
	// Args fill the key's {{name}} placeholders; "count" chooses a plural.
	Args map[string]Value
	// Cell is the name of a state cell whose value shows.
	Cell string
	// Plain is a string, number or bool shown as it is.
	Plain any
}

// T is a translation key, with arguments as name, value pairs; a value is
// a [Value], a cell's [State.Ref] or a plain string, number or bool.
func T(key string, args ...any) Value {
	v := Value{Key: key}

	for i := 0; i+1 < len(args); i += 2 {
		name, _ := args[i].(string) //nolint:errcheck // a name that isn't a string is skipped
		if name == "" {
			continue
		}

		if v.Args == nil {
			v.Args = map[string]Value{}
		}

		if a, ok := args[i+1].(Words); ok {
			v.Args[name] = a.words()
		} else {
			v.Args[name] = Plain(args[i+1])
		}
	}

	return v
}

// Plain is a value shown as it is: a string, a number or a bool.
func Plain(v any) Value { return Value{Plain: v} }

// Words are what an element shows: a [Value], or a [State] itself, which
// the element then follows.
type Words interface{ words() Value }

func (v Value) words() Value { return v }

type wireValue struct {
	Key  string           `json:"key,omitempty"`
	Args map[string]Value `json:"args,omitempty"`
	Cell string           `json:"cell,omitempty"`
	V    json.RawMessage  `json:"v,omitempty"`
}

var errValue = errors.New("a value is a key, a cell or a plain string, number or bool")

func (v Value) MarshalJSON() ([]byte, error) {
	w := wireValue{Key: v.Key, Args: v.Args, Cell: v.Cell}

	if v.Key == "" && v.Cell == "" {
		raw, err := json.Marshal(v.Plain)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errValue, err)
		}

		w.V = raw
	}

	out, err := json.Marshal(w)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errValue, err)
	}

	return out, nil
}

func (v *Value) UnmarshalJSON(data []byte) error {
	var w wireValue
	if err := json.Unmarshal(data, &w); err != nil {
		return fmt.Errorf("%w: %w", errValue, err)
	}

	*v = Value{Key: w.Key, Args: w.Args, Cell: w.Cell}

	if len(w.V) == 0 || w.Key != "" || w.Cell != "" {
		return nil
	}

	d := json.NewDecoder(bytes.NewReader(w.V))
	d.UseNumber()

	if err := d.Decode(&v.Plain); err != nil {
		return fmt.Errorf("%w: %w", errValue, err)
	}

	switch p := v.Plain.(type) {
	case nil, string, bool:
	case json.Number:
		f, err := strconv.ParseFloat(p.String(), 64)
		if err != nil {
			return fmt.Errorf("%w: %w", errValue, err)
		}

		v.Plain = f
	default:
		return errValue
	}

	return nil
}

// Keyed gives the element a key of its own, unique among its siblings, so
// it keeps its place in patches when the elements around it move.
func (n Node) Keyed(key string) Node {
	n.Key = key

	return n
}

// Primary makes a button the main one.
func (n Node) Primary() Node {
	n.Props.Tone = "primary"

	return n
}

// Danger makes a button one that removes or stops something.
func (n Node) Danger() Node {
	n.Props.Tone = "danger"

	return n
}

// Muted makes a text, or a download, quieter; Strong, bolder; Mono,
// monospaced.
func (n Node) Muted() Node  { return n.tone("muted") }
func (n Node) Strong() Node { return n.tone("strong") }
func (n Node) Mono() Node   { return n.tone("mono") }

func (n Node) tone(t string) Node {
	n.Props.Tone = t

	return n
}

// Arg sends a value with a button's action, as the event's [Event.Value].
//
// Deprecated: a callback holds what it needs.
func (n Node) Arg(v string) Node {
	n.Props.Arg = v

	return n
}

// WithValue sets a control's value: a field's text, a select's choice or a
// checkbox's "true".
func (n Node) WithValue(v Value) Node {
	n.Props.Value = new(v)

	return n
}

// WithHint adds help under a field, or detail under an empty state.
func (n Node) WithHint(v Value) Node {
	n.Props.Hint = new(v)

	return n
}

// Number makes a field take a number; Multiline, several lines; Markdown,
// Markdown text, in the host's markdown input (an editor with its preview),
// the form getting the Markdown source.
func (n Node) Number() Node    { return n.input("number") }
func (n Node) Multiline() Node { return n.input("multiline") }
func (n Node) Markdown() Node  { return n.input("markdown") }

func (n Node) input(kind string) Node {
	n.Props.Input = kind

	return n
}

// Required marks a control a form can't be sent without.
func (n Node) Required() Node {
	n.Props.Required = true

	return n
}

// Paged gives a table or a list a pager: the page shown (from 1), how
// many there are, and what a move does ([OnPage]).
func (n Node) Paged(page, pages Value, on Handler) Node {
	n.Props.Value, n.Props.Pages = new(page), new(pages)

	return n.set(slotPage, on)
}

func el(t Type, p Props, children ...Node) Node {
	n := Node{Type: t, Props: p, Children: children}
	for _, c := range children {
		n.waiting = n.waiting || c.waiting
	}

	return n
}

// Stack lays children out one under the other.
func Stack(children ...Node) Node { return el(TypeStack, Props{}, children...) }

// Row lays children out side by side, wrapping on a narrow screen.
func Row(children ...Node) Node { return el(TypeRow, Props{}, children...) }

// Grid lays children out in cols columns, one column on a phone.
func Grid(cols int, children ...Node) Node { return el(TypeGrid, Props{Cols: cols}, children...) }

// Section is a titled panel.
func Section(title Value, children ...Node) Node {
	return el(TypeSection, Props{Text: new(title)}, children...)
}

// Heading is a heading, level 2 under the page's own title.
func Heading(text Words) Node { return el(TypeHeading, Props{Text: new(text.words()), Level: 2}) }

// Subheading is a heading of level 3.
func Subheading(text Words) Node { return el(TypeHeading, Props{Text: new(text.words()), Level: 3}) }

// Text is a paragraph.
func Text(text Words) Node { return el(TypeText, Props{Text: new(text.words())}) }

// Link goes to a path in the host or an https address.
func Link(text Value, href string) Node { return el(TypeLink, Props{Text: new(text), Href: href}) }

// Button does on when pressed ([OnClick]).
func Button[A Trigger](text Value, on A) Node {
	return el(TypeButton, Props{Text: new(text)}).set(slotClick, handlerOf(on))
}

// Submit is a button that sends its form.
func Submit(text Value) Node { return el(TypeButton, Props{Text: new(text), Submit: true}) }

// Form does on with its controls' values, by name, when submitted
// ([OnSubmit]).
func Form[A Trigger](on A, children ...Node) Node {
	return el(TypeForm, Props{}, children...).set(slotSubmit, handlerOf(on))
}

// Field is a labelled text input.
func Field(name string, label Value) Node {
	return el(TypeField, Props{Name: name, Text: new(label)})
}

// Select is a labelled choice among options.
func Select(name string, label Value, options ...Option) Node {
	return el(TypeSelect, Props{Name: name, Text: new(label), Options: options})
}

// Choice is one of a select's options.
func Choice(value string, label Value) Option { return Option{Value: value, Label: label} }

// Checkbox is a labelled box; its form sends "true" or "false".
func Checkbox(name string, label Value) Node {
	return el(TypeCheckbox, Props{Name: name, Text: new(label)})
}

// Table has a header per column and a [TableRow] per row; on a phone each
// row shows as a card.
func Table(columns []Value, rows ...Node) Node {
	return el(TypeTable, Props{Columns: columns}, rows...)
}

// TableRow is one row of a table, an element per column.
func TableRow(cells ...Node) Node { return el(TypeTableRow, Props{}, cells...) }

// Status is a chip in one of the host's states, with its words.
func Status(status string, text Words) Node {
	return el(TypeStatus, Props{Status: status, Text: new(text.words())})
}

// Chart is a time series: lines over time, read in unit.
func Chart(title Value, unit string, series ...Series) Node {
	return el(TypeChart, Props{Text: new(title), Unit: unit, Series: series})
}

// Empty says there is nothing to show.
func Empty(text Words) Node { return el(TypeEmpty, Props{Text: new(text.words())}) }

// Loading says something is on its way.
func Loading(text Words) Node { return el(TypeLoading, Props{Text: new(text.words())}) }

// Dialog is a modal that shows while open is true; closing it does
// onClose ([OnClose]).
func Dialog[A Trigger](title, open Value, onClose A, children ...Node) Node {
	return el(TypeDialog, Props{Text: new(title), Value: new(open)}, children...).set(slotClose, handlerOf(onClose))
}

// Tabs shows the tab whose key is selected; choosing another does on
// with its key ([OnChange]).
func Tabs[A Trigger](selected Value, on A, tabs ...Node) Node {
	return el(TypeTabs, Props{Value: new(selected)}, tabs...).set(slotChange, handlerOf(on))
}

// Tab is one of a [Tabs], keyed by key, its label and its content.
func Tab(key string, label Value, children ...Node) Node {
	return el(TypeTab, Props{Text: new(label)}, children...).Keyed(key)
}

// List is items one under the other, a line between them, each an
// [Item]; [Node.Paged] gives it a pager.
func List(items ...Node) Node { return el(TypeList, Props{}, items...) }

// Item is one entry of a [List]: its children side by side, wrapping on a
// phone; a [Stack] among them takes the room the others leave, its first
// text the entry's name and the others its details.
func Item(children ...Node) Node { return el(TypeItem, Props{}, children...) }

// Image shows the picture at src, a path in the host or an https address,
// as a small thumbnail that opens it; alt says what it shows.
func Image(alt Value, src string) Node { return el(TypeImage, Props{Text: new(alt), Href: src}) }

// Download is a link that saves what href points at, drawn as a button;
// [Node.Muted] draws it quieter and [Node.WithHint] explains it.
func Download(text Value, href string) Node {
	return el(TypeDownload, Props{Text: new(text), Href: href})
}

// Logo is an installed plugin's logo, as its repository shows it, beside
// words that name it.
func Logo(plugin string) Node { return el(TypeLogo, Props{Name: plugin}) }
