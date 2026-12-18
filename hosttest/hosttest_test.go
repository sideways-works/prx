package hosttest_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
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
type kitHost struct{}

type kitPage struct {
	as    hosttest.Viewer
	page  *plugin.KitPage
	tree  prx.Node
	takes []string
}

func holds(as hosttest.Viewer, access string) bool { return slices.Contains(grants[as], access) }

func (kitHost) Open(tb testing.TB, page string, as hosttest.Viewer, props map[string]string) (hosttest.Page, bool) {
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

	return &kitPage{as: as, page: p, tree: p.Last.Tree, takes: takes}, true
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

	n := hosttest.Key(tb, p, e.Key)
	if need := n.Props.Server[e.Action]; need != "" && !holds(p.as, need) {
		return hosttest.Outcome{Refused: true}
	}

	a, err := p.page.Event(tb.Context(), e)
	if err != nil {
		tb.Fatal(err)
	}

	if a.Tree.Type != "" {
		p.tree = a.Tree
	}

	return hosttest.Outcome{Problem: a.Problem}
}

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
func (kitHost) Module(tb testing.TB, path string) ([]byte, string, bool) {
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
func TestTheKitPassesInProcess(t *testing.T) { hosttest.Run(t, kitHost{}) }

// The kit host's origins: its pages', and its plugins' own UI's.
const (
	pageOrigin = "https://forge.example"
	uiOrigin   = "https://ui.forge-plugins.example"
)

// UI serves the bundle's listed files under its digest, each checked
// against its listed digest as a host checks the release at install, and
// the frame document at the bundle's root.
func (kitHost) UI(tb testing.TB, p string) (hosttest.Served, bool) {
	tb.Helper()

	header := http.Header{
		"Content-Security-Policy":     {prx.FramePolicyFor(uiOrigin, pageOrigin)},
		"X-Content-Type-Options":      {"nosniff"},
		"Cache-Control":               {"public, max-age=31536000, immutable"},
		"Access-Control-Allow-Origin": {"*"},
	}
	at := uiOrigin + "/" + hosttest.BundleDigest() + "/"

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
func (kitHost) Component(tb testing.TB, tag string, as hosttest.Viewer, props map[string]string) (map[string]string, bool) {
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
func (kitHost) Frame(testing.TB) hosttest.Frame {
	return hosttest.Frame{
		PageOrigin: pageOrigin,
		Sandbox:    "allow-scripts",
		Src:        uiOrigin + "/" + hosttest.BundleDigest() + "/#prx-host=" + url.QueryEscape(pageOrigin),
	}
}
