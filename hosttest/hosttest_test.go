package hosttest_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/hosttest"
	"github.com/sideways-works/prx/plugin"
)

// grants are what each of the kit's viewers holds.
var grants = map[hosttest.Viewer][]string{
	hosttest.Reader: {hosttest.Read},
	hosttest.Writer: {hosttest.Read, hosttest.Write},
}

// kitHost is the smallest host there is: the plugin in the test's own
// process, driven through plugin.Kit, its accesses checked as a host
// checks them.
type kitHost struct {
	// unpinned says an admin removed the plugin's pin
	unpinned bool
	// writes counts the writes the plugin's tools made, and kept are the
	// writing tools' answers by their keys
	writes int
	calls  int
	kept   map[string]keptCall
	made   map[string]madeWrite
}

type kitPage struct {
	h      *kitHost
	as     hosttest.Viewer
	page   *plugin.KitPage
	tree   prx.Node
	takes  []string
	access string
	// out says the viewer signed out
	out bool
}

func holds(as hosttest.Viewer, access string) bool { return slices.Contains(grants[as], access) }

func (h *kitHost) Open(tb testing.TB, page string, as hosttest.Viewer, props map[string]string) (hosttest.Page, bool) {
	tb.Helper()

	host := plugin.HostFunc(func(c prx.HostCall) prx.HostAnswer {
		if c.Call != prx.HostRequire {
			return prx.HostAnswer{Call: c.Call, ID: c.ID, Error: "no such call"}
		}

		raw, _ := json.Marshal(holds(as, c.Key)) //nolint:errcheck,errchkjson // a bool

		return prx.HostAnswer{Call: c.Call, ID: c.ID, Answer: raw}
	})

	kit, err := plugin.NewKit(hosttest.App, host, nil, hosttest.Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	pages, err := kit.Plugin.Runtime.Pages()
	if err != nil {
		tb.Fatal(err)
	}

	i := slices.IndexFunc(pages, func(d prx.PageDef) bool { return d.Name == page })
	if i < 0 || !holds(as, pages[i].Access) {
		return nil, false
	}

	takes := pages[i].Props

	p, err := kit.Open(tb.Context(), page, prx.Caller{Subject: string(as), Role: string(as)}, "en", taken(props, takes))
	if err != nil {
		tb.Fatal(err)
	}

	return &kitPage{h: h, as: as, page: p, tree: p.Last.Tree, takes: takes, access: pages[i].Access}, true
}

// taken are the props of props a page takes, as a host passes them.
func taken(props map[string]string, takes []string) map[string]string {
	out := map[string]string{}

	for k, v := range props {
		if slices.Contains(takes, k) {
			out[k] = v
		}
	}

	return out
}

func (p *kitPage) Props(tb testing.TB, props map[string]string) {
	tb.Helper()

	a, err := p.page.Props(tb.Context(), taken(props, p.takes))
	if err != nil {
		tb.Fatal(err)
	}

	p.tree = a.Tree
}

func (p *kitPage) Tree() prx.Node { return p.tree }

func (p *kitPage) Cell(id string) json.RawMessage { return p.page.State[id] }

func (p *kitPage) Event(tb testing.TB, e prx.Input) hosttest.Outcome {
	tb.Helper()

	switch {
	case p.out:
		return hosttest.Outcome{Refused: true, Code: prx.CodeSignedOut}
	case p.h.unpinned:
		return hosttest.Outcome{Refused: true, Code: prx.CodeGone}
	case !holds(p.as, p.access):
		return hosttest.Outcome{Refused: true, Code: prx.CodeForbidden}
	}

	n, ok := onPage(p.tree, e.Key)
	if !ok || n.Props.On != e.Action {
		return hosttest.Outcome{Refused: true, Code: prx.CodeInvalid}
	}

	if need := n.Props.Server[e.Action]; need != "" && !holds(p.as, need) {
		return hosttest.Outcome{Refused: true, Code: prx.CodeForbidden}
	}

	before := *p.page

	a, err := p.page.Event(tb.Context(), e)
	if err != nil {
		tb.Fatal(err)
	}

	if a.Tree.Type == "" {
		return hosttest.Outcome{Problem: a.Problem}
	}

	if err := keeps(tb, &a.Tree); err != nil {
		*p.page = before

		return hosttest.Outcome{Code: prx.CodeFailed}
	}

	p.tree = a.Tree

	return hosttest.Outcome{Problem: a.Problem}
}

// Again renders the page again from the cells the host holds.
func (p *kitPage) Again(tb testing.TB) {
	tb.Helper()

	a, err := p.page.Again(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}

	p.tree = a.Tree
}

// SignOut ends the page's viewer's session.
func (p *kitPage) SignOut(testing.TB) { p.out = true }

// Unpin removes the plugin's pin until tb ends.
func (h *kitHost) Unpin(tb testing.TB) {
	tb.Helper()

	h.unpinned = true

	tb.Cleanup(func() { h.unpinned = false })
}

// onPage is the element of tree whose full key is key.
func onPage(n prx.Node, key string) (prx.Node, bool) {
	if n.Key == key {
		return n, true
	}

	for _, c := range n.Children {
		if f, ok := onPage(c, key); ok {
			return f, true
		}
	}

	return prx.Node{}, false
}

// keeps checks a tree as a host does before it keeps it.
func keeps(tb testing.TB, tree *prx.Node) error {
	tb.Helper()

	if err := prx.Validate(tree); err != nil {
		return err
	}

	if err := described(tb).CheckTree(tree); err != nil {
		return err
	}

	raw, err := json.Marshal(tree)
	if err != nil {
		return fmt.Errorf("the tree: %w", err)
	}

	if len(raw) > prx.MaxTreeBytes {
		return errTooLarge
	}

	return nil
}

var errTooLarge = errors.New("the tree is over prx.MaxTreeBytes")

// described is the reference plugin's describe answer's ui, as a host
// reads it.
func described(tb testing.TB) prx.Described {
	tb.Helper()

	p, err := plugin.New(hosttest.App, hosttest.Options()...)
	if err != nil {
		tb.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		tb.Fatal(err)
	}

	var d struct {
		UI prx.Described `json:"ui"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		tb.Fatal(err)
	}

	if err := d.UI.CheckElements(hosttest.Name); err != nil {
		tb.Fatal(err)
	}

	return d.UI
}

// Module serves the module describe names, from the release, checked as
// a host checks it.
func (*kitHost) Module(tb testing.TB, path string) ([]byte, string, bool) {
	tb.Helper()

	if path != described(tb).Module || prx.CheckModule(hosttest.Release(), path) != nil {
		return nil, "", false
	}

	body, err := fs.ReadFile(hosttest.Release(), path)
	if err != nil {
		tb.Fatal(err)
	}

	return body, "text/javascript; charset=utf-8", true
}

// The kit passes against the smallest host, so a host that fails it
// fails for what it does.
func TestTheKitPassesInProcess(t *testing.T) { hosttest.Run(t, &kitHost{}) }

// The kit host's origins: its pages', and its plugins' own UI's.
const (
	pageOrigin = "https://forge.example"
	// uiDomain holds each pin's own UI origin, named by its bundle's
	// digest.
	uiDomain = "forge-plugins.example"
)

// uiOrigin is the reference plugin's pin's own UI origin: a host name
// label is at most 63 characters, so it holds the digest's first 32.
func uiOrigin() string { return "https://" + hosttest.BundleDigest()[:32] + "." + uiDomain }

// UI serves the bundle's listed files under its digest, each checked
// against its listed digest as a host checks the release at install, and
// the frame document at the bundle's root.
func (*kitHost) UI(tb testing.TB, p string) (hosttest.Served, bool) {
	tb.Helper()

	header := http.Header{
		"Content-Security-Policy":     {prx.FramePolicyFor(uiOrigin(), pageOrigin)},
		"X-Content-Type-Options":      {"nosniff"},
		"Cache-Control":               {"public, max-age=31536000, immutable"},
		"Access-Control-Allow-Origin": {"*"},
	}
	at := uiOrigin() + "/"

	if p == "" {
		header.Set("Content-Type", "text/html; charset=utf-8")

		return hosttest.Served{URL: at, Header: header, Body: prx.FrameDocument(hosttest.BundleEntry)}, true
	}

	sum, ok := hosttest.BundleFiles()[p]
	if !ok {
		return hosttest.Served{}, false
	}

	body, err := fs.ReadFile(hosttest.Release(), p)
	if err != nil {
		tb.Fatal(err)
	}

	if got := sha256.Sum256(body); hex.EncodeToString(got[:]) != sum {
		return hosttest.Served{}, false
	}

	header.Set("Content-Type", mime.TypeByExtension(path.Ext(p)))

	return hosttest.Served{URL: at + p, Header: header, Body: body}, true
}

// Component mounts the element where describe's mount of it says, for a
// viewer who holds its access, with the props the mount passes.
func (*kitHost) Component(tb testing.TB, tag string, as hosttest.Viewer, props map[string]string) (map[string]string, bool) {
	tb.Helper()

	d := described(tb)

	e := slices.IndexFunc(d.Elements, func(e prx.ElementInfo) bool { return e.Tag == tag })
	m := slices.IndexFunc(d.Mounts, func(m prx.MountInfo) bool { return m.Element == tag })

	if e < 0 || m < 0 || !holds(as, d.Elements[e].Access) {
		return nil, false
	}

	return d.Mounts[m].Pass(props), true
}

// Frame frames the plugin's UI: no admin trusts it.
func (*kitHost) Frame(testing.TB) hosttest.Frame {
	return hosttest.Frame{
		PageOrigin: pageOrigin,
		Sandbox:    "allow-scripts",
		Src:        uiOrigin() + "/#prx-host=" + url.QueryEscape(pageOrigin),
		Label:      hosttest.Name,
	}
}

// UIRequest answers GET and HEAD on the UI origin with what UI serves at
// the address's path, 404 where it serves nothing, and refuses every other
// method.
func (h *kitHost) UIRequest(tb testing.TB, method, address string) (int, http.Header) {
	tb.Helper()

	if method != http.MethodGet && method != http.MethodHead {
		return http.StatusMethodNotAllowed, http.Header{"Allow": {"GET, HEAD"}}
	}

	u, err := url.Parse(address)
	if err != nil || u.Scheme+"://"+u.Host != uiOrigin() {
		return http.StatusNotFound, http.Header{}
	}

	r, ok := h.UI(tb, strings.TrimPrefix(u.Path, "/"))
	if !ok {
		return http.StatusNotFound, http.Header{}
	}

	return http.StatusOK, r.Header
}

// TrustedModule mounts the module's element in the page: the kit host
// offers trust.
func (*kitHost) TrustedModule(testing.TB) (hosttest.Frame, bool) {
	return hosttest.Frame{PageOrigin: pageOrigin, InPage: true, Label: hosttest.Name}, true
}

// Unapproved draws a placeholder naming the plugin.
func (*kitHost) Unapproved(testing.TB) hosttest.Frame {
	return hosttest.Frame{PageOrigin: pageOrigin, Placeholder: true, Label: hosttest.Name}
}

// Trusted frames the bundle as when no admin trusts the plugin.
func (h *kitHost) Trusted(tb testing.TB) hosttest.Frame {
	tb.Helper()

	return h.Frame(tb)
}
