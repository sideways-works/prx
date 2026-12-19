package hosttest

import "github.com/sideways-works/prx"

// elements is a page that holds every element of prx.Types once at least,
// for a host to show it holds and draws them all.
func elements(c *prx.Ctx) prx.Node {
	// prx:use-client
	tab := prx.UseState(c, "one")
	p := prx.Plain

	return prx.Shell(p("Elements"),
		prx.SideNav(p("Nav"),
			prx.NavItem(p("Counter"), "/counter", prx.Glyph("layers")).Current(),
			prx.NavGroup(p("Group"), prx.NavItem(p("Elements"), "/elements", prx.Logo(Name)))),
		prx.Title(p("Elements"), p("Every one")),
		prx.Section(p("Layout"),
			prx.Row(prx.Text(p("row"))),
			prx.Grid(2, prx.Text(p("a")), prx.Text(p("b"))),
			prx.Heading(p("Heading")),
			prx.Para(prx.Text(p("A paragraph with")), prx.Link(p("a link"), "/counter")),
			prx.Callout(prx.Text(p("A callout"))),
			prx.Split(prx.Panel(p("Main"), prx.Crumbs(prx.Link(p("Home"), "/"))), prx.Pills(prx.Link(p("Pill"), "/"))),
		),
		prx.Form(prx.OnSubmit(func(prx.Values) {}),
			prx.Field("name", p("Name")),
			prx.Field("notes", p("Notes")).Markdown().Keyed(KeyMarkdownField),
			prx.Select("kind", p("Kind"), prx.Option{Value: "a", Label: p("A")}),
			prx.Checkbox("ok", p("OK")),
			prx.Radios("how", p("How"), "a", prx.Option{Value: "a", Label: p("A")}),
			prx.Segments("seg", p("Segment"), "", prx.Option{Value: "", Label: p("Any")}),
			prx.Submit(p("Save")),
		),
		prx.Table([]prx.Value{p("Column")}, prx.TableRow(prx.Text(p("cell")))),
		prx.Data(p("Data"), []prx.Head{prx.Col(p("Name"))},
			prx.DataRow(prx.Name("/counter", prx.Logo(Name), p("name"), p("detail")), prx.Tag(p("tag")),
				prx.Check(prx.OnClick(func() {}), "1", p("Pick")))),
		prx.Card(prx.Text(p("Card"))),
		prx.Status("passed", p("Passed")),
		prx.Chips(p("Chips"), prx.Tag(p("chip"))),
		prx.Chart(p("Chart"), "s", prx.Series{Label: p("series"), X: []float64{1, 2}, Y: []float64{3, 4}}),
		prx.Spark(p("Spark"), 1, 2, 3),
		prx.Bars(p("Bars"), "s", nil, p(""), prx.Bar(p("bar"), p("note"), 0, prx.Part{Kind: "run", Value: 1})),
		prx.Meter(p("Meter"), 1, 2),
		prx.Tiles(p("Tiles"), prx.Tile(p("Tile"), p("1"), prx.Text(p("note")))),
		prx.Facts(p("Facts"), prx.Fact(p("Fact"), prx.Text(p("value")))),
		prx.Header(prx.Logo(Name), p("Header"), prx.Text(p("about")), prx.None(),
			prx.Command(p("Command"), prx.Option{Value: "run it", Label: p("Run")})),
		prx.Copy("copied", p("Copy")),
		prx.Markdown(p("Markdown"), p("# Markdown")),
		prx.Filters(prx.OnSubmit(func(prx.Values) {}), p("Filters"), p("none"), []prx.Node{prx.Field("q", p("Search"))}, nil),
		prx.List(prx.Item(prx.Text(p("item")))),
		prx.Tabs(tab.Ref(), prx.OnChange(func(v string) { tab.Set(v) }), prx.Tab("one", p("One"), prx.Empty(p("Empty"))), prx.Tab("two", p("Two"))),
		prx.Dialog(p("Dialog"), p(false), prx.OnClose(func() {}), prx.Loading(p("Loading"))),
		prx.Skeleton.Lines(2),
		prx.Image(p("Image"), "/logo.png"),
		prx.Download(p("Download"), "/file.txt"),
		prx.Embed("prx-conformance-embed", p("Embed"), "{}"),
		prx.Element(ElementTag, p("Card"), map[string]prx.Value{"title": p("Elements"), "count": tab.Ref()}).
			OnElement(prx.OnElement(func(prx.ElementEvent) {})),
	)
}
