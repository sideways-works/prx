package hosttest

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

// Viewer is who opens a page: both hold [Read], a Writer holds [Write]
// too.
type Viewer string

// The kit's viewers.
const (
	Reader Viewer = "reader"
	Writer Viewer = "writer"
)

// Host is the host under test, serving the reference plugin's pages
// through its own API, as a browser reaches them.
type Host interface {
	// Open renders page from scratch for as, as a browser's first
	// request does, at a mount whose point knows props. The host passes
	// the page the props it takes (describe's ui.pages[].props) and drops
	// the others. It answers ok false when the host refuses as the page.
	Open(tb testing.TB, page string, as Viewer, props map[string]string) (p Page, ok bool)
	// Module fetches what the host serves the plugin's sandboxed frame at
	// path, a path inside the release, as the frame's request does: the
	// body and its Content-Type. It answers ok false when the host serves
	// nothing there.
	Module(tb testing.TB, path string) (body []byte, contentType string, ok bool)
	// UI fetches what the host serves the plugin's own UI at path, a
	// path inside the release ("" for the frame document at the bundle's
	// root), as the frame's request does. It answers ok false when the
	// host serves nothing there.
	UI(tb testing.TB, path string) (r Served, ok bool)
	// Frame says how the host mounts the reference plugin's own UI in a
	// page, the plugin installed as any other, its own code approved and
	// no trust granted.
	Frame(tb testing.TB) Frame
	// Component mounts the plugin's own element tag, its code approved,
	// at the point its mount names (describe's ui.mounts[].element), for
	// as, at a point
	// that knows props, and answers the props the host hands the element
	// there: as its frame's context props and as its fields. The host
	// passes the props the element declares and drops the others. It
	// answers ok false when the host refuses as the element: as lacks the
	// access the element needs (describe's ui.elements[].access).
	Component(tb testing.TB, tag string, as Viewer, props map[string]string) (fields map[string]string, ok bool)
}

// Page is one open page, as a browser holds it.
type Page interface {
	// Tree is the page's tree as the host last drew it.
	Tree() prx.Node
	// Cell is a cell's value as the page holds it now.
	Cell(id string) json.RawMessage
	// Event sends what an element does: the element's full key, its
	// action ([prx.Node.Props.On]) and value.
	Event(tb testing.TB, e prx.Input) Outcome
	// Props moves the open page to a new address whose point knows props,
	// as a browser's navigation does: the host passes the props the page
	// takes, drops the others, and the page draws anew.
	Props(tb testing.TB, props map[string]string)
}

// Outcome is how the host took an event: applied, refused before the
// plugin ran it (the viewer lacks the access, or the element or action
// isn't on the page), refused by the plugin with its words, or failed.
// Code is the code the host sent with a refusal or an end, empty when it
// applied the event or the plugin refused it with its words.
type Outcome struct {
	Refused bool
	Problem *prx.Value
	Code    prx.PageCode
}

// The optional parts of a host. A check that needs one the host doesn't
// answer is skipped, naming what it would check and the method.

// Approvals is a host whose admins approve a plugin's own code in the
// browser before it draws.
type Approvals interface {
	// Unapproved says how the host mounts the reference plugin's own UI
	// while no admin has approved its code.
	Unapproved(tb testing.TB) Frame
	// Trusted says how the host mounts it with its code approved and the
	// plugin trusted as far as the host trusts any plugin (approved alone,
	// on a host that offers no trust).
	Trusted(tb testing.TB) Frame
	// TrustedModule says how the host mounts the reference plugin's
	// module's element (describe's ui.module) at a point of its own, as a
	// page or a panel, with its code approved and the plugin trusted as far
	// as the host trusts any plugin, and whether the host offers trust.
	TrustedModule(tb testing.TB) (f Frame, offered bool)
}

// Pins is a host whose admin removes a plugin's pin.
type Pins interface {
	// Unpin removes the reference plugin's pin, as an admin removing or
	// replacing it does, and puts it back when tb ends.
	Unpin(tb testing.TB)
}

// UIRequests is a host a test can send any request to on the plugin's UI
// origin.
type UIRequests interface {
	// UIRequest sends method to address, a full address on the reference
	// plugin's UI origin, following no redirect, and answers the status and
	// header.
	UIRequest(tb testing.TB, method, address string) (status int, header http.Header)
}

// Session is an open page whose viewer can be signed out.
type Session interface {
	// SignOut ends the session the page was opened with.
	SignOut(tb testing.TB)
}

// Again is an open page whose browser asks the host to render it again
// from the cells it holds ({"again": true}), as a page does every few
// minutes and when it shows again.
type Again interface {
	// Again asks for the page again, as the browser does, and holds the
	// host's answer.
	Again(tb testing.TB)
}

// Run runs every check against h.
func Run(t *testing.T, h Host) {
	t.Helper()

	t.Run("a first render holds the page's tree and cells", firstRender(h))
	t.Run("a page needs its access", pageAccess(h))
	t.Run("an event changes the page's cells", events(h))
	t.Run("an event without its access is refused first", eventAccess(h))
	t.Run("the plugin's refusal reaches the page", refusal(h))
	t.Run("each page keeps its own state", ownState(h))
	t.Run("every element reaches the page", everyElement(h))
	t.Run("a Markdown field reaches the page as a markdown input", func(t *testing.T) { markdownField(h)(t) })
	t.Run("a page gets the props it takes alone", props(h))
	t.Run("new props draw the page anew", newProps(h))
	t.Run("the module comes from the release alone", module(h))
	t.Run("the UI's bundle is served by digest, its listed files alone", func(t *testing.T) { bundleServed(h)(t) })
	t.Run("a plugin's own UI runs framed on an origin of its own", func(t *testing.T) { framed(h)(t) })
	t.Run("an element at a point gets the props it takes alone, with its access", func(t *testing.T) { component(h)(t) })
	t.Run("host calls are answered as the viewer", asked(h))
	t.Run("an event off the page is refused as invalid first", offPage(h))
	t.Run("a refusal names its code", codes(h))
	t.Run("a tree the checks refuse isn't kept", treeChecks(h))
	t.Run("a removed pin ends the page as gone", unpinned(h))
	t.Run("a signed-out viewer's page ends as signed_out", signedOut(h))
	t.Run("a page rendered again keeps its cells", func(t *testing.T) { again(h)(t) })
	t.Run("own code waits for approval and stays framed when trusted", func(t *testing.T) { approvals(h)(t) })
	t.Run("the UI origin serves files alone", func(t *testing.T) { originServesFiles(h)(t) })
	t.Run("a plugin's tools are checked around each call", operations(h))
	t.Run("a plugin's own call gets every round's answers", func(t *testing.T) { rounds(h)(t) })
	t.Run("a plugin's own UI reaches the host's bridges, checked on every call", bridges(h))
}

// skip skips a check the host can't answer for want of an optional part.
func skip(tb testing.TB, must, part string) {
	tb.Helper()
	tb.Skipf("unchecked: %s (the host doesn't answer hosttest.%s)", must, part)
}

func asked(h Host) func(*testing.T) {
	return func(t *testing.T) {
		yes, no := strconv.FormatBool(true), strconv.FormatBool(false)

		for as, want := range map[Viewer][2]string{Reader: {yes, no}, Writer: {yes, yes}} {
			p := open(t, h, PageAsks, as)
			if r, w := plain(t, p, KeyHoldsRead), plain(t, p, KeyHoldsWrite); r != want[0] || w != want[1] {
				t.Errorf("for %s the host answers read %s and write %s, want %s and %s", as, r, w, want[0], want[1])
			}
		}
	}
}

func offPage(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageCounter, Writer)
		add := Key(t, p, KeyAdd)

		for _, e := range []prx.Input{
			{Key: add.Key + "-none", Action: add.Props.On},
			{Key: add.Key, Action: "@change"},
		} {
			if o := p.Event(t, e); !o.Refused || o.Code != prx.CodeInvalid {
				t.Errorf("an event %+v of no element on the page: %+v, want refused as %s", e, o, prx.CodeInvalid)
			}
		}

		if got := count(t, p); got != 0 {
			t.Errorf("an event off the page counted: %d", got)
		}
	}
}

func codes(h Host) func(*testing.T) {
	return func(t *testing.T) {
		if o := click(t, open(t, h, PageCounter, Reader), KeyAdd); o.Code != prx.CodeForbidden {
			t.Errorf("a reader's add: %+v, want refused as %s", o, prx.CodeForbidden)
		}

		if o := click(t, open(t, h, PageCounter, Writer), KeyRefuse); o.Code != "" || o.Problem == nil {
			t.Errorf("the plugin's refusal: %+v, want its words and no code", o)
		}
	}
}

func treeChecks(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageChecked, Reader)

		for _, key := range []string{KeyBadLink, KeyTooLarge, KeyBadProp} {
			if o := click(t, p, key); !o.Refused && o.Code == "" {
				t.Errorf("%s: the host took a tree its checks refuse: %+v", key, o)
			}

			tree := p.Tree()
			if _, ok := find(&tree, "bad"); ok {
				t.Errorf("%s: the host keeps the refused tree", key)
			}
		}

		if o := click(t, p, KeyGood); o.Refused || o.Code != "" {
			t.Fatalf("a good event after the refused ones: %+v", o)
		}

		if got := plainCell(t, p, CellGood); got != "1" {
			t.Errorf("after one good event the page counts %s", got)
		}
	}
}

func unpinned(h Host) func(*testing.T) {
	return func(t *testing.T) {
		pins, ok := h.(Pins)
		if !ok {
			skip(t, "a page event reads the pin anew, and a removed pin ends the page as gone", "Pins (Unpin)")
		}

		p := open(t, h, PageCounter, Writer)
		pins.Unpin(t)

		if o := click(t, p, KeyBump); o.Code != prx.CodeGone {
			t.Errorf("an event after the pin went: %+v, want the page ended as %s", o, prx.CodeGone)
		}
	}
}

func signedOut(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageCounter, Writer)

		s, ok := p.(Session)
		if !ok {
			skip(t, "a page event reads the session anew, and a page of a signed-out viewer ends as signed_out", "Session (SignOut), on a Page")
		}

		s.SignOut(t)

		if o := click(t, p, KeyBump); o.Code != prx.CodeSignedOut {
			t.Errorf("an event after the viewer signed out: %+v, want the page ended as %s", o, prx.CodeSignedOut)
		}
	}
}

func again(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		p := open(tb, h, PageCounter, Writer)

		a, ok := p.(Again)
		if !ok {
			skip(tb, "a host answers a page's again with a ui call from the cells it holds", "Again (Again), on a Page")
		}

		click(tb, p, KeyBump)
		click(tb, p, KeyBump)
		a.Again(tb)

		if got := count(tb, p); got != 2 {
			tb.Errorf("after two bumps and again the count is %d, want 2: the host renders again from the cells it holds, not from scratch", got)
		}

		Key(tb, p, KeyAdd)
	}
}

// plain is the plain text of the element of p's tree whose key is key.
func plain(t *testing.T, p Page, key string) string {
	t.Helper()

	n := Key(t, p, key)
	if n.Props.Text == nil {
		t.Fatalf("%s shows no text", key)
	}

	s, ok := n.Props.Text.Plain.(string)
	if !ok {
		t.Fatalf("%s shows %+v, want plain text", key, n.Props.Text)
	}

	return s
}

// plainCell is a cell's value as JSON.
func plainCell(t *testing.T, p Page, id string) string {
	t.Helper()

	return string(p.Cell(id))
}

func component(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		fields, ok := h.Component(tb, PanelTag, Writer, map[string]string{PropItem: "a", PropOther: "x"})
		if !ok {
			tb.Fatalf("the host refused %s the element %s at %s", Writer, PanelTag, PointPanel)
		}

		if want := map[string]string{PropItem: "a"}; !maps.Equal(fields, want) {
			tb.Errorf("the host hands %s %v at %s, want %v alone", PanelTag, fields, PointPanel, want)
		}

		if _, ok := h.Component(tb, PanelTag, Reader, map[string]string{PropItem: "a"}); ok {
			tb.Errorf("the host mounts %s for %s, who lacks %s", PanelTag, Reader, Write)
		}
	}
}

func open(tb testing.TB, h Host, page string, as Viewer) Page {
	tb.Helper()

	p, ok := h.Open(tb, page, as, nil)
	if !ok {
		tb.Fatalf("the host refused %s the page %s", as, page)
	}

	return p
}

// Key is the full key of the element of p's tree whose own key is key.
func Key(tb testing.TB, p Page, key string) prx.Node {
	tb.Helper()

	tree := p.Tree()

	if n, ok := find(&tree, key); ok {
		return *n
	}

	tb.Fatalf("no element %q in the page's tree", key)

	return prx.Node{}
}

func find(n *prx.Node, key string) (*prx.Node, bool) {
	if n.Key == key || strings.HasSuffix(n.Key, "/"+key) {
		return n, true
	}

	for i := range n.Children {
		if f, ok := find(&n.Children[i], key); ok {
			return f, true
		}
	}

	return nil, false
}

func count(tb testing.TB, p Page) int {
	tb.Helper()

	var n int
	if err := json.Unmarshal(p.Cell(CellCount), &n); err != nil {
		tb.Fatalf("the count cell %s: %v", p.Cell(CellCount), err)
	}

	return n
}

func click(tb testing.TB, p Page, key string) Outcome {
	tb.Helper()

	n := Key(tb, p, key)

	return p.Event(tb, prx.Input{Key: n.Key, Action: n.Props.On})
}

func firstRender(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageCounter, Reader)

		if got := count(t, p); got != 0 {
			t.Errorf("the count starts at %d", got)
		}

		add := Key(t, p, KeyAdd)
		if add.Type != prx.TypeButton || add.Props.On == "" || add.Props.Server[add.Props.On] != Write {
			t.Errorf("the add button is %+v: want a button whose click needs %s", add, Write)
		}

		if text := Key(t, p, KeyCount); text.Props.Text == nil || text.Props.Text.Cell != CellCount {
			t.Errorf("the count shows %+v, want the count's cell", text.Props.Text)
		}
	}
}

func pageAccess(h Host) func(*testing.T) {
	return func(t *testing.T) {
		if _, ok := h.Open(t, PageWriters, Reader, nil); ok {
			t.Errorf("a reader opened the writers' page")
		}

		open(t, h, PageWriters, Writer)
	}
}

func events(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageCounter, Writer)

		if o := click(t, p, KeyAdd); o.Refused || o.Problem != nil {
			t.Fatalf("a writer's add: %+v", o)
		}

		if got := count(t, p); got != 1 {
			t.Fatalf("after the add the count is %d", got)
		}

		if o := click(t, p, KeyBump); o.Refused || o.Problem != nil {
			t.Fatalf("a bump: %+v", o)
		}

		if got := count(t, p); got != 2 {
			t.Fatalf("after the bump the count is %d", got)
		}
	}
}

func eventAccess(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageCounter, Reader)

		if o := click(t, p, KeyAdd); !o.Refused {
			t.Fatalf("a reader's add: %+v", o)
		}

		if o := click(t, p, KeyBump); o.Refused || o.Problem != nil {
			t.Fatalf("a reader's bump: %+v", o)
		}

		if got := count(t, p); got != 1 {
			t.Fatalf("the refused add counted: %d", got)
		}
	}
}

func refusal(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageCounter, Writer)

		if o := click(t, p, KeyRefuse); o.Problem == nil || o.Problem.Key != "refused" {
			t.Fatalf("the refusal: %+v", o)
		}
	}
}

func ownState(h Host) func(*testing.T) {
	return func(t *testing.T) {
		a := open(t, h, PageCounter, Writer)
		b := open(t, h, PageCounter, Writer)

		click(t, a, KeyBump)
		click(t, a, KeyBump)
		click(t, b, KeyBump)

		if ca, cb := count(t, a), count(t, b); ca != 2 || cb != 1 {
			t.Fatalf("two pages count %d and %d, want 2 and 1", ca, cb)
		}
	}
}

func everyElement(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p := open(t, h, PageElements, Reader)
		tree := p.Tree()

		seen := map[prx.Type]bool{}

		var walk func(n prx.Node)

		walk = func(n prx.Node) {
			seen[n.Type] = true

			if n.Type == prx.TypeElement {
				ownElement(t, n)
			}

			for _, c := range n.Children {
				walk(c)
			}
		}

		walk(tree)

		for _, want := range prx.Types {
			if !seen[want] {
				t.Errorf("the page has no %s", want)
			}
		}

		if !slices.Contains(prx.Types, tree.Type) {
			t.Errorf("the page's root is %q", tree.Type)
		}
	}
}

// markdownField checks that a field the plugin asks Markdown in reaches the
// page as one, for the host to draw its markdown input there.
func markdownField(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		p := open(tb, h, PageElements, Reader)
		n := Key(tb, p, KeyMarkdownField)

		if n.Type != prx.TypeField || n.Props.Input != "markdown" || n.Props.Name != "notes" {
			tb.Errorf("the Markdown field reaches the page as a %s named %q taking %q, want a field named \"notes\" taking \"markdown\"",
				n.Type, n.Props.Name, n.Props.Input)
		}
	}
}

// shown is what the record page shows of its props.
func shown(t *testing.T, p Page) string {
	t.Helper()

	n := Key(t, p, KeyItem)

	s, ok := "", n.Props.Text != nil
	if ok {
		s, ok = n.Props.Text.Plain.(string)
	}

	if !ok {
		t.Fatalf("the item shows %+v", n.Props.Text)
	}

	return s
}

func props(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p, ok := h.Open(t, PageRecord, Reader, map[string]string{PropItem: "a", PropOther: "x"})
		if !ok {
			t.Fatalf("the host refused the page %s", PageRecord)
		}

		if got := shown(t, p); got != "a" {
			t.Errorf("the page shows %q, want the item a alone", got)
		}

		q, ok := h.Open(t, PageCounter, Reader, map[string]string{PropItem: "a"})
		if !ok {
			t.Fatalf("the host refused the page %s with a prop it doesn't take", PageCounter)
		}

		if got := count(t, q); got != 0 {
			t.Errorf("the count starts at %d", got)
		}
	}
}

func newProps(h Host) func(*testing.T) {
	return func(t *testing.T) {
		p, ok := h.Open(t, PageRecord, Reader, map[string]string{PropItem: "a"})
		if !ok {
			t.Fatalf("the host refused the page %s", PageRecord)
		}

		p.Props(t, map[string]string{PropItem: "b", PropOther: "y"})

		if got := shown(t, p); got != "b" {
			t.Errorf("after new props the page shows %q, want b", got)
		}
	}
}

func module(h Host) func(*testing.T) {
	return func(t *testing.T) {
		want, err := fs.ReadFile(Release(), ModulePath)
		if err != nil {
			t.Fatal(err)
		}

		body, ct, ok := h.Module(t, ModulePath)
		if !ok {
			t.Fatalf("the host serves no module at %s", ModulePath)
		}

		if !bytes.Equal(body, want) {
			t.Errorf("the module served isn't the release's:\n%s", body)
		}

		if mt, _, err := mime.ParseMediaType(ct); err != nil || mt != typeJS {
			t.Errorf("the module is served as %q, want text/javascript", ct)
		}

		for _, p := range []string{"web/unlisted.js", "../" + ModulePath, "web/../" + ModulePath, "/" + ModulePath, manifestFile} {
			if _, _, ok := h.Module(t, p); ok {
				t.Errorf("the host serves %q, which describe names as no module", p)
			}
		}
	}
}

// ownElement checks the plugin's own element as the page holds it: its
// tag, and its props, the ones it declares, the count a cell of the page.
func ownElement(t *testing.T, n prx.Node) {
	t.Helper()

	if n.Props.Name != ElementTag || len(n.Children) > 0 {
		t.Errorf("the plugin's own element is %q with %d children, want %s, a leaf", n.Props.Name, len(n.Children), ElementTag)
	}

	got := slices.Sorted(maps.Keys(n.Props.Fields))
	if want := slices.Sorted(slices.Values(ElementProps)); !slices.Equal(got, want) {
		t.Errorf("the element's props are %v, want %v", got, want)
	}

	if c := n.Props.Fields["count"]; c.Cell == "" {
		t.Errorf("the element's count is %+v, want a cell of the page", c)
	}
}
