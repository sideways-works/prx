package prx

// Icons are the glyphs a glyph, a button or a download may show.
var Icons = []string{
	"layers", "output", "file", "copy", "trash", "down", "search", "more", "chev", "ext",
	"pass", "cached", "wait", "skip", "helm",
}

// Looks style words: mono, muted, strong and medium weights, sizes from xs
// to xl, struck through, pushed to the line's end, kept on one line, with
// figures of one width, broken anywhere, on a line of their own, set in
// from the start, and, for a line, its parts flowing with room between or
// kept close on one line; plain draws a link as its words alone, and grow
// takes the room left on a line.
var Looks = []string{
	"mono", "muted", "strong", "medium", "xs", "sm", "md", "lg", "xl", "strike", "end",
	"nowrap", "tabular", "break", "block", "indent", "flex", "lead", "tight", "plain", "grow",
}

// Spaces are the room an element may keep above it, in quarters of a rem.
var Spaces = []string{"0.5", "1", "1.5", "2", "3", "4", "5", "6", "8", "10"}

// Look styles an element's words with words from [Looks].
func (n Node) Look(looks ...string) Node {
	n.Props.Look = append(n.Props.Look, looks...)

	return n
}

// Spaced keeps room above an element, one of [Spaces].
func (n Node) Spaced(space string) Node {
	n.Props.Space = space

	return n
}

// Flow lays children out one under the other, each keeping the room it
// asks for with [Node.Spaced].
func Flow(children ...Node) Node { return el(TypeStack, Props{Tone: "flow"}, children...) }

// Name is a row's name: a logo, the name in mono and a detail under it,
// linking to href.
func Name(href string, logo Node, name, detail Value) Node {
	return el(TypeName, Props{Href: href, Text: new(name), Hint: new(detail)}, logo.Keyed("logo"))
}

// Shell lays a page out beside its navigation: on a wide screen the title
// and the navigation in a column, on a phone the title over a row of chips.
func Shell(title Value, nav Node, content ...Node) Node {
	return el(TypeShell, Props{Text: new(title)}, append([]Node{nav.Keyed("nav")}, content...)...)
}

// SideNav is a page's own navigation, labelled for readers: [NavItem]s
// and [NavGroup]s, and a [Para] under them.
func SideNav(label Value, children ...Node) Node {
	return el(TypeSideNav, Props{Text: new(label)}, children...)
}

// NavGroup is navigation items under a heading.
func NavGroup(title Value, items ...Node) Node {
	return el(TypeNavGroup, Props{Text: new(title)}, items...)
}

// NavItem goes to href; icon, a [Logo], a [Glyph] or a [Status] drawn as
// its state's mark alone, goes before its words.
func NavItem(text Value, href string, icon Node) Node {
	return el(TypeNavItem, Props{Text: new(text), Href: href}, icon.Keyed("icon"))
}

// Counted adds a number to a navigation item, a tab or a title.
func (n Node) Counted(v Value) Node {
	n.Props.Count = new(v)

	return n
}

// Shortly gives a navigation item shorter words for a phone.
func (n Node) Shortly(v Value) Node {
	n.Props.Short = new(v)

	return n
}

// Current marks the navigation item of the page shown, ticks a check, or
// marks a bar as its chart's legend says.
func (n Node) Current() Node {
	n.Props.Current = true

	return n
}

// Disabled makes a check one that can't be used.
func (n Node) Disabled() Node {
	n.Props.Disabled = true

	return n
}

// Sized sets a logo's or a glyph's size, in rem.
func (n Node) Sized(rem float64) Node {
	n.Props.Size = rem

	return n
}

// WithIcon puts a glyph before a button's or a download's words.
func (n Node) WithIcon(icon string) Node {
	n.Props.Icon = icon

	return n
}

// WithPlaceholder shows an example in an empty field.
func (n Node) WithPlaceholder(v Value) Node {
	n.Props.Placeholder = new(v)

	return n
}

// Search makes a field a search, with its glyph.
func (n Node) Search() Node { return n.input("search") }

// Inline lays a select's label beside it rather than above.
func (n Node) Inline() Node { return n.tone("inline") }

// Small makes a paragraph's words smaller; Quiet, smaller and muted.
func (n Node) Small() Node { return n.tone("small") }
func (n Node) Quiet() Node { return n.tone("quiet") }

// Build makes a link one to a build, underlined with dots.
func (n Node) Build() Node { return n.tone("build") }

// Strike draws a text struck through, as something removed.
func (n Node) Strike() Node { return n.tone("strike") }

// Glyph is one of the host's glyphs, by name, from [Icons].
func Glyph(name string) Node { return el(TypeGlyph, Props{Icon: name}) }

// Para is a line of words: its children, texts, links, tags and chips,
// flow inline.
func Para(children ...Node) Node { return el(TypePara, Props{}, children...) }

// Title is a heading with a number after it and a note at the line's end.
func Title(text Value, note Value) Node {
	return el(TypeTitle, Props{Text: new(text), Hint: new(note), Level: 2})
}

// Lesser makes a title a smaller one, under the page's own.
func (n Node) Lesser() Node {
	n.Props.Level = 3

	return n
}

// Tiles are figures side by side, two on a phone.
func Tiles(label Value, tiles ...Node) Node { return el(TypeTiles, Props{Text: new(label)}, tiles...) }

// Tile is one figure: its label, its value and a note under it.
func Tile(label, value Value, note Node) Node {
	return el(TypeTile, Props{Text: new(label), Value: new(value)}, note.Keyed("note"))
}

// Bars is a chart of bars on one scale, a row each: how long things took
// and, from a bar's start, when. legend names each kind of part, as an
// option of the kind's value and its words, in the order they are drawn;
// marked names what a marked bar is. Every bar is read out with its label
// and note, and its parts differ in pattern, not in colour alone.
func Bars(label Value, unit string, legend []Option, marked Value, bars ...Node) Node {
	return el(TypeBars, Props{Text: new(label), Unit: unit, Options: legend, Hint: new(marked)}, bars...)
}

// Bar is one row of a bar chart: its label, the note read after it, and
// its parts from start on.
func Bar(label, note Value, start float64, parts ...Part) Node {
	return el(TypeBar, Props{Text: new(label), Hint: new(note), Start: start, Parts: parts})
}

// To makes a bar's label a link to href.
func (n Node) To(href string) Node {
	n.Props.Href = href

	return n
}

// Filters is a form that does on with its values as soon as a control
// changes ([OnSubmit]): grid holds its fields side by side, bar its
// quieter controls under them. On a phone all but the first field wait
// behind one button, whose words are label and whose detail is summary.
func Filters[A Trigger](on A, label, summary Value, grid []Node, bar []Node) Node {
	return el(TypeFilters, Props{Text: new(label), Hint: new(summary)},
		Row(grid...).Keyed("grid"), Row(bar...).Keyed("bar")).set(slotSubmit, handlerOf(on))
}

// Segments are buttons joined in a row, one of them pressed: in a form it
// is a control named name; elsewhere a press does what [Node.OnPress] says
// with its value.
func Segments(name string, label Value, value string, options ...Option) Node {
	return el(TypeSegments, Props{Name: name, Text: new(label), Value: new(Plain(value)), Options: options})
}

// OnPress makes segments outside a form do on when pressed ([OnChange]).
func (n Node) OnPress(on Handler) Node { return n.set(slotChange, on) }

// Data is a table of [DataRow]s under heads; on a phone each row shows as
// its [Card], or as a card of its cells labelled by their heads.
func Data(label Value, heads []Head, rows ...Node) Node {
	return el(TypeData, Props{Text: new(label), Heads: heads}, rows...)
}

// Col is a data table's column; End lines its values up at the end.
func Col(label Value) Head { return Head{Label: label} }

// EndCol is a column of numbers, lined up at the end.
func EndCol(label Value) Head { return Head{Label: label, End: true} }

// QuietCol is a column whose label only readers hear.
func QuietCol(label Value) Head { return Head{Label: label, Quiet: true} }

// Selecting adds a column of boxes to a data table: the head's box does
// on ([OnClick]), ticked when all is true. Each row brings its own
// [Check]. The table's page stays its own.
func (n Node) Selecting(on Handler, all bool) Node {
	n.Props.Current = all

	return n.set(slotSelect, on)
}

// DataRow is one row of a data table: its first cell names the row.
func DataRow(cells ...Node) Node { return el(TypeDataRow, Props{}, cells...) }

// Dim draws a data row on the page's ground rather than the panel's, as
// one that was removed.
func (n Node) Dim() Node { return n.tone("dim") }

// WithCard gives a data row the card it shows as on a phone.
func (n Node) WithCard(card Node) Node {
	n.Children = append(n.Children, card.Keyed("card"))

	return n
}

// Card is a row's look on a phone: head on its first line, a status
// among it at the line's end, then lines.
func Card(head Node, lines ...Node) Node {
	return el(TypeCard, Props{}, append([]Node{head.Keyed("head")}, lines...)...)
}

// Indented lines a card's lines up past its head's logo.
func (n Node) Indented() Node { return n.tone("indent") }

// Check is a box that does on with value when ticked or cleared
// ([OnChange], [OnClick]); label names it for readers.
func Check[A Trigger](on A, value string, label Value) Node {
	return el(TypeCheck, Props{Arg: value, Text: new(label)}).set(slotChange, handlerOf(on))
}

// Tag is a version's tag, or a version, in a small box; Strong draws the
// box darker.
func Tag(text Words) Node { return el(TypeTag, Props{Text: new(text.words())}) }

// Command is a command to copy: choices switch between commands by their
// labels, and label sits above it; with none, value is the command.
func Command(label Value, choices ...Option) Node {
	return el(TypeCommand, Props{Text: new(label), Options: choices})
}

// File is a file's path above what it holds, each choice a form of it to
// copy, such as its content and a command that writes it.
func File(path Value, choices ...Option) Node {
	return el(TypeCommand, Props{Text: new(path), Options: choices, Tone: "file"})
}

// Copy is a button that copies value, named label for readers.
func Copy(value string, label Value) Node {
	return el(TypeCopy, Props{Arg: value, Text: new(label)})
}

// Crumbs are the way to the page shown: links, then the page's own words.
func Crumbs(children ...Node) Node { return el(TypeCrumbs, Props{}, children...) }

// Header is a page's head: a logo, a title, a line about it and, beside
// it, an aside such as a command; extras follow the title on its line.
func Header(logo Node, title Value, about Node, aside Node, extras ...Node) Node {
	kids := []Node{logo.Keyed("logo"), about.Keyed("about"), aside.Keyed("aside")}
	if len(extras) > 0 {
		kids = append(kids, Row(extras...).Keyed("extras"))
	}

	return el(TypeHeader, Props{Text: new(title)}, kids...)
}

// None is an element that draws nothing, for a place left empty.
func None() Node { return el(TypeStack, Props{}) }

// Facts are labelled values: a strip of boxes, or, as Side, a column, or,
// as Pairs, labels beside values.
func Facts(label Value, facts ...Node) Node {
	return el(TypeFacts, Props{Text: new(label)}, facts...)
}

// Side lays facts out as a column; Pairs, labels beside their values.
func (n Node) Side() Node  { return n.tone("side") }
func (n Node) Pairs() Node { return n.tone("pairs") }

// Fact is one labelled value; value flows inline.
func Fact(label Value, value ...Node) Node {
	return el(TypeFact, Props{Text: new(label)}, value...)
}

// Markdown is text in Markdown, as a project's README, rendered as GitHub
// renders it, with GitHub's allowlist of HTML. With a label it is a framed
// document; without one it reads as words of the page, inline in a [Para].
func Markdown(label Value, text Value) Node {
	return el(TypeMarkdown, Props{Text: new(label), Value: new(text)})
}

// Embed draws one of the extension's own elements, from the module it
// ships, handed data as its data attribute: what a description can't
// draw, such as a graph to pan and zoom. label names it for a screen
// reader and stands for it in the terminal.
func Embed(element string, label Value, data string) Node {
	return el(TypeEmbed, Props{Name: element, Text: new(label), Value: new(Plain(data))})
}

// Meter is a share of a whole as a bar, filled to fill of of; label
// reads it out, as "64 of 359 ran".
func Meter(label Value, fill, of float64) Node {
	return el(TypeMeter, Props{Text: new(label), Fill: fill, Of: of})
}

// Radios are choices of which one is taken, each with its hint.
func Radios(name string, legend Value, value string, options ...Option) Node {
	return el(TypeRadios, Props{Name: name, Text: new(legend), Value: new(Plain(value)), Options: options})
}

// Explained is a choice with a line that explains it.
func Explained(value string, label, hint Value) Option {
	return Option{Value: value, Label: label, Hint: new(hint)}
}

// Callout is a line set off by a bar, warning of something.
func Callout(children ...Node) Node { return el(TypeCallout, Props{}, children...) }

// Panel is a box around its children; Strong draws its border darker.
func Panel(label Value, children ...Node) Node {
	return el(TypePanel, Props{Text: new(label)}, children...)
}

// Split lays main and side out side by side on a wide screen, side
// narrower; Wide gives side more room.
func Split(main, side Node) Node {
	return el(TypeSplit, Props{}, main.Keyed("main"), side.Keyed("side"))
}

// Wide gives a split's side more room.
func (n Node) Wide() Node { return n.tone("wide") }

// Chips are navigation items side by side as boxes, the current one
// filled: views of one list, each with an address of its own.
func Chips(label Value, items ...Node) Node { return el(TypeChips, Props{Text: new(label)}, items...) }

// Beside sets a panel's title and its note beside its content.
func (n Node) Beside(note Value) Node {
	n.Props.Hint = new(note)

	return n.tone("beside")
}

// Framed draws a panel as a notice in a strong frame, read out when it
// shows.
func (n Node) Framed() Node { return n.tone("status") }

// Narrow keeps filters of one field to a narrow column.
func (n Node) Narrow() Node { return n.tone("narrow") }

// Pills are links side by side in boxes.
func Pills(links ...Node) Node { return el(TypePills, Props{}, links...) }

// Spark is a small line of recent values, oldest first, the highest at
// the top; label says in words what it shows, as the line alone never does.
func Spark(label Value, values ...float64) Node {
	return el(TypeSpark, Props{Text: new(label), Series: []Series{{Label: label, Y: values}}})
}
