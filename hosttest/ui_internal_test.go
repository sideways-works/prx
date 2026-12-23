package hosttest

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"runtime"
	"sync"
	"testing"

	"github.com/sideways-works/prx"
)

// recorder is a testing.TB that notes a failure, for checks that must fail.
type recorder struct {
	testing.TB

	mu     sync.Mutex
	failed bool
	// said are the failures' words
	said []string
}

func (r *recorder) Helper()                           {}
func (r *recorder) Errorf(format string, args ...any) { r.fail(fmt.Sprintf(format, args...)) }
func (r *recorder) Fatalf(format string, args ...any) {
	r.fail(fmt.Sprintf(format, args...))
	runtime.Goexit()
}
func (r *recorder) Fatal(args ...any) { r.fail(fmt.Sprint(args...)); runtime.Goexit() }

func (r *recorder) fail(said string) {
	r.mu.Lock()
	r.failed, r.said = true, append(r.said, said)
	r.mu.Unlock()
}

func (r *recorder) Context() context.Context { return context.Background() }

// fails says whether check fails.
func fails(check func(testing.TB)) bool {
	r := &recorder{}
	done := make(chan struct{})

	go func() {
		defer close(done)

		check(r)
	}()

	<-done

	return r.failed
}

const (
	pageOrigin = "https://forge.example"
	// sharedOrigin serves every pin's UI under its digest's path: a
	// host must not.
	sharedOrigin = "https://ui.forge-plugins.example"
)

// uiOrigin is the reference plugin's pin's own UI origin.
var uiOrigin = "https://" + BundleDigest()[:32] + ".forge-plugins.example" //nolint:gochecknoglobals // the kit's digest is computed

// uiHost serves the bundle as a host should, and frames it; its fields
// make it do otherwise.
type uiHost struct {
	Host

	inPage, sameOrigin, everyFile, mutable, noCORS, shared bool
	policy                                                 string
}

func (h uiHost) UI(_ testing.TB, p string) (Served, bool) {
	policy := h.policy
	if policy == "" {
		policy = prx.FramePolicyFor(uiOrigin, pageOrigin)
	}

	header := http.Header{
		"Content-Security-Policy":     {policy},
		"X-Content-Type-Options":      {"nosniff"},
		"Cache-Control":               {"public, max-age=31536000, immutable"},
		"Access-Control-Allow-Origin": {"*"},
		"Content-Type":                {"text/javascript"},
	}

	if h.mutable {
		header.Set("Cache-Control", "no-cache")
	}

	if h.noCORS {
		header.Del("Access-Control-Allow-Origin")
	}

	at := uiOrigin + "/"
	if h.shared {
		at = sharedOrigin + "/" + BundleDigest() + "/"
	}

	if p == "" {
		header.Set("Content-Type", "text/html")

		return Served{URL: at, Header: header, Body: prx.FrameDocument(BundleEntry)}, true
	}

	if _, ok := BundleFiles()[p]; !ok && (!h.everyFile || !fs.ValidPath(p)) {
		return Served{}, false
	}

	body, err := fs.ReadFile(Release(), p)
	if err != nil {
		return Served{}, false
	}

	if len(p) > 5 && p[len(p)-5:] == ".json" {
		header.Set("Content-Type", "application/json")
	}

	return Served{URL: at + p, Header: header, Body: body}, true
}

func (h uiHost) Frame(testing.TB) Frame {
	switch {
	case h.inPage:
		return Frame{PageOrigin: pageOrigin, InPage: true}
	case h.shared:
		return Frame{PageOrigin: pageOrigin, Sandbox: "allow-scripts", Src: sharedOrigin + "/" + BundleDigest() + "/#prx-host=" + url.QueryEscape(pageOrigin)}
	case h.sameOrigin:
		return Frame{PageOrigin: pageOrigin, Sandbox: "allow-scripts allow-same-origin", Src: pageOrigin + "/" + BundleDigest() + "/#prx-host=" + url.QueryEscape(pageOrigin)}
	}

	return Frame{PageOrigin: pageOrigin, Sandbox: "allow-scripts", Src: uiOrigin + "/#prx-host=" + url.QueryEscape(pageOrigin)}
}

func TestTheUIChecksPassAHostThatFramesItsBundle(t *testing.T) {
	bundleServed(uiHost{})(t)
	framed(uiHost{})(t)
}

// A host that mounts an untrusted plugin's UI in its page, frames it on
// its own origin or lets it reach the page's, or serves the bundle loosely
// fails the kit.
func TestTheUIChecksFailAHostThatTrustsUnasked(t *testing.T) {
	for name, c := range map[string]func(testing.TB){
		"in the page":               framed(uiHost{inPage: true}),
		"on the page's origin":      framed(uiHost{sameOrigin: true}),
		"every file":                bundleServed(uiHost{everyFile: true}),
		"cached as mutable":         bundleServed(uiHost{mutable: true}),
		"without CORS":              bundleServed(uiHost{noCORS: true}),
		"on a shared origin":        bundleServed(uiHost{shared: true}),
		"framed on a shared origin": framed(uiHost{shared: true}),
		"another policy":            bundleServed(uiHost{policy: "script-src *"}),
		"'self' alone":              bundleServed(uiHost{policy: prx.FramePolicy + "; frame-ancestors " + pageOrigin}),
	} {
		if !fails(c) {
			t.Errorf("the kit passes a host that serves the UI %s", name)
		}
	}
}

// panelHost mounts the panel as a host should; its fields make it do
// otherwise.
type panelHost struct {
	Host

	everyProp, anyViewer bool
}

func (h panelHost) Component(_ testing.TB, tag string, as Viewer, props map[string]string) (map[string]string, bool) {
	if tag != PanelTag || (as != Writer && !h.anyViewer) {
		return nil, false
	}

	if h.everyProp {
		return props, true
	}

	return map[string]string{PropItem: props[PropItem]}, true
}

// A host that hands a mounted element props it doesn't take, or mounts it
// for a viewer without its access, fails the kit.
func TestTheComponentCheckFailsAHostThatPassesTooMuch(t *testing.T) {
	component(panelHost{})(t)

	for name, h := range map[string]panelHost{
		"every prop": {everyProp: true},
		"any viewer": {anyViewer: true},
	} {
		if !fails(component(h)) {
			t.Errorf("the kit passes a host that mounts the element with %s", name)
		}
	}
}

// approvingHost approves a plugin's own code as a host should; its fields
// make it do otherwise.
type approvingHost struct {
	uiHost

	loadsUnapproved, trustsInPage, unlabelled, moduleInPageUnoffered bool
}

func (h approvingHost) Unapproved(testing.TB) Frame {
	if h.loadsUnapproved {
		f := h.Frame(nil)
		f.Label = Name

		return f
	}

	return Frame{PageOrigin: pageOrigin, Placeholder: true, Label: Name}
}

func (h approvingHost) Trusted(testing.TB) Frame {
	f := h.Frame(nil)
	if h.trustsInPage {
		f = Frame{PageOrigin: pageOrigin, InPage: true}
	}

	if !h.unlabelled {
		f.Label = "Plugin " + Name
	}

	return f
}

func (h approvingHost) TrustedModule(testing.TB) (Frame, bool) {
	if h.moduleInPageUnoffered {
		return Frame{PageOrigin: pageOrigin, InPage: true, Label: Name}, false
	}

	return Frame{PageOrigin: pageOrigin, InPage: true, Label: Name}, true
}

// A host that loads own code before approval, mounts a trusted plugin's
// bundle in its page, or draws no plugin's name on the frame fails the
// kit.
func TestTheApprovalCheckFailsAHostThatTrustsABundle(t *testing.T) {
	approvals(approvingHost{})(t)

	for name, h := range map[string]approvingHost{
		"loads unapproved code":    {loadsUnapproved: true},
		"mounts a trusted bundle":  {trustsInPage: true},
		"labels no plugin's frame": {unlabelled: true},
	} {
		if !fails(approvals(h)) {
			t.Errorf("the kit passes a host that %s", name)
		}
	}
}

// originHost answers requests on the UI origin as a host should; its
// fields make it do otherwise.
type originHost struct {
	uiHost

	takesPost, redirects, routes, cookie, otherPins bool
}

func (h originHost) UIRequest(_ testing.TB, method, address string) (int, http.Header) {
	header := http.Header{}
	if h.cookie {
		header.Set("Set-Cookie", "s=1")
	}

	u, err := url.Parse(address)
	if err != nil || u.Scheme+"://"+u.Host != uiOrigin {
		return http.StatusNotFound, header
	}

	p := u.Path[min(1, len(u.Path)):]

	switch {
	case method != http.MethodGet && method != http.MethodHead && !h.takesPost:
		return http.StatusMethodNotAllowed, header
	case h.redirects && p == "ui":
		return http.StatusMovedPermanently, header
	case h.routes && p == "routes/ping":
		return http.StatusOK, header
	case h.otherPins && len(p) > 64 && p[64] == '/':
		return http.StatusOK, header
	}

	if _, ok := h.UI(nil, p); ok {
		return http.StatusOK, header
	}

	return http.StatusNotFound, header
}

// A UI origin that takes a POST, redirects, serves a route or sets a
// cookie fails the kit.
func TestTheOriginCheckFailsAnOriginThatServesMore(t *testing.T) {
	originServesFiles(originHost{})(t)

	for name, h := range map[string]originHost{
		"takes a POST":   {takesPost: true},
		"redirects":      {redirects: true},
		"serves a route": {routes: true},
		"sets a cookie":  {cookie: true},
	} {
		if !fails(originServesFiles(h)) {
			t.Errorf("the kit passes a UI origin that %s", name)
		}
	}
}
