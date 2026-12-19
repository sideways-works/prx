package prx_test

import (
	"encoding/json"
	"testing"

	"github.com/sideways-works/prx"
)

// keyAll keys every element by its place, as a render does.
func keyAll(n *prx.Node, key string) {
	n.Key = key
	for i := range n.Children {
		keyAll(&n.Children[i], key+"/"+string(rune('a'+i)))
	}
}

func TestTheArtifactElementsPassValidation(t *testing.T) {
	page := prx.Shell(prx.Plain("Artifacts"),
		prx.SideNav(prx.Plain("Stores"),
			prx.NavItem(prx.Plain("All artifacts"), "/artifacts", prx.Glyph("layers")).Counted(prx.Plain(306)).Current(),
			prx.NavGroup(prx.Plain("Packages"), prx.NavItem(prx.Plain("npm"), "/artifacts?service=npm", prx.Logo("npm").Sized(1.25)).Shortly(prx.Plain("npm"))),
			prx.Para(prx.Text(prx.Plain("Add one on")), prx.Link(prx.Plain("Settings"), "/settings/plugins"))),
		prx.Title(prx.Plain("All artifacts"), prx.Plain("Newest first")).Counted(prx.Plain(306)),
		prx.Tiles(prx.Plain("Usage"), prx.Tile(prx.Plain("Stored"), prx.Plain("61.8 GiB"), prx.Text(prx.Plain("in the stores")))),
		prx.Filters("filter", prx.Plain("Filters"), prx.Plain("none on"),
			[]prx.Node{prx.Field("q", prx.Plain("Search")).Search().WithPlaceholder(prx.Plain("Name"))},
			[]prx.Node{prx.Segments("source", prx.Plain("Source"), "", prx.Option{Value: "", Label: prx.Plain("Any")})}),
		prx.Data(prx.Plain("Packages"), []prx.Head{prx.Col(prx.Plain("Package")), prx.EndCol(prx.Plain("Versions")), prx.QuietCol(prx.Plain("Actions"))},
			prx.DataRow(prx.Name("/artifacts/x", prx.Logo("registry"), prx.Plain("acme/api"), prx.Plain("image")),
				prx.Tag(prx.Plain("1.8.2")), prx.Check("pick", "1.8.2", prx.Plain("Pick 1.8.2"))).
				WithCard(prx.Card(prx.Text(prx.Plain("acme/api")), prx.Text(prx.Plain("64 versions")).Look("muted", "sm")).Indented())).
			Selecting(prx.Named("all"), false),
		prx.Header(prx.Logo("registry").Sized(3), prx.Plain("acme/api"), prx.Text(prx.Plain("Container image")),
			prx.Command(prx.Plain("Pull"), prx.Option{Value: "docker pull a:1", Label: prx.Plain("Tag")})),
		prx.Facts(prx.Plain("About"), prx.Fact(prx.Plain("Latest"), prx.Text(prx.Plain("1.8.2")).Look("mono"))).Pairs(),
		prx.Markdown(prx.Plain("README"), prx.Plain("# acme")),
		prx.Radios("how", prx.Plain("What happens"), "hide", prx.Explained("hide", prx.Plain("Hide it"), prx.Plain("The files stay."))),
		prx.Callout(prx.Text(prx.Plain("Still in use."))),
		prx.Split(prx.Panel(prx.Plain("Where"), prx.Crumbs(prx.Link(prx.Plain("Artifacts"), "/artifacts"))), prx.Pills(prx.Link(prx.Plain("web"), "/pipelines/web"))).Wide(),
		prx.Copy("docker pull a:1", prx.Plain("Copy")).Spaced("4"),
		prx.None(),
	)
	keyAll(&page, "root")

	if err := prx.Validate(&page); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRefusesAnUnknownLook(t *testing.T) {
	bad := map[string]string{
		"an unknown glyph":  `{"k":"r","t":"glyph","p":{"icon":"skull"}}`,
		"a size too large":  `{"k":"r","t":"logo","p":{"name":"npm","size":9}}`,
		"a negative size":   `{"k":"r","t":"logo","p":{"name":"npm","size":-1}}`,
		"an unknown space":  `{"k":"r","t":"text","p":{"space":"7"}}`,
		"an unknown look":   `{"k":"r","t":"text","p":{"look":["mono","blink"]}}`,
		"a head as object":  `{"k":"r","t":"data","p":{"heads":[{"label":{"v":{"html":"<b>"}}}]}}`,
		"a hint as object":  `{"k":"r","t":"radios","p":{"options":[{"value":"a","label":{"v":"A"},"hint":{"v":{"x":1}}}]}}`,
		"a count as object": `{"k":"r","t":"navitem","p":{"count":{"v":[1]}}}`,
	}

	for why, tree := range bad {
		// A value of the wrong shape is refused on reading already.
		var n prx.Node
		if err := json.Unmarshal([]byte(tree), &n); err != nil {
			continue
		}

		if err := prx.Validate(&n); err == nil {
			t.Errorf("%s passed", why)
		}
	}
}

func TestASelectAllBoxSendsItsAction(t *testing.T) {
	n := prx.Data(prx.Plain("Versions"), nil).Selecting(prx.Named("all"), true)
	if !n.Sends("all") || n.Sends("other") {
		t.Fatalf("a data table selecting by %q sends %v", n.Props.Select, n.Sends("all"))
	}
}

// A bar chart passes with its legend, marks and links; a bar of a kind
// that isn't a word, a length below 0 or a link elsewhere is refused.
func TestBarsPassValidation(t *testing.T) {
	legend := []prx.Option{prx.Choice("wait", prx.Plain("Waiting")), prx.Choice("run", prx.Plain("Running"))}
	chart := prx.Bars(prx.Plain("Critical path"), "seconds", legend, prx.Plain("On the critical path"),
		prx.Bar(prx.Plain("compile"), prx.Plain("10 s waiting, 1 m 48 s running"), 0, prx.Part{Kind: "wait", Value: 10}, prx.Part{Kind: "run", Value: 108}).
			To("/builds/r/main/7?job=compile").Current(),
		prx.Bar(prx.Plain("test"), prx.Plain("2 m 30 s running"), 150, prx.Part{Kind: "run", Value: 150}),
	)
	keyAll(&chart, "root")

	if err := prx.Validate(&chart); err != nil {
		t.Fatal(err)
	}

	for why, part := range map[string]prx.Part{"a kind with a space": {Kind: "a b", Value: 1}, "a negative length": {Kind: "run", Value: -1}} {
		bad := prx.Bars(prx.Plain("x"), "", nil, prx.Plain(""), prx.Bar(prx.Plain("a"), prx.Plain(""), 0, part))
		keyAll(&bad, "root")

		if err := prx.Validate(&bad); err == nil {
			t.Errorf("%s passed", why)
		}
	}

	away := prx.Bars(prx.Plain("x"), "", nil, prx.Plain(""), prx.Bar(prx.Plain("a"), prx.Plain(""), 0).To("//elsewhere.example"))
	keyAll(&away, "root")

	if err := prx.Validate(&away); err == nil {
		t.Error("a bar linking to another host passed")
	}
}

// Each kind of field goes on the wire as its input, which the host draws:
// Markdown in its markdown input.
func TestAFieldCarriesItsKind(t *testing.T) {
	field := func() prx.Node { return prx.Field("body", prx.Plain("Body")) }
	kinds := map[string]prx.Node{
		"":          field(),
		"number":    field().Number(),
		"multiline": field().Multiline(),
		"markdown":  field().Markdown().Required().WithValue(prx.Plain("# Notes")),
		"search":    field().Search(),
	}

	for want, n := range kinds {
		keyAll(&n, "root")

		if err := prx.Validate(&n); err != nil {
			t.Fatalf("a %q field: %v", want, err)
		}

		data, err := json.Marshal(n)
		if err != nil {
			t.Fatal(err)
		}

		var wire struct {
			P struct {
				Input string `json:"input"`
			} `json:"p"`
		}

		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}

		if wire.P.Input != want {
			t.Errorf("a %q field goes as %s", want, data)
		}
	}
}
