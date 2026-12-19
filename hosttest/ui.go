package hosttest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

// BundleEntry is the reference plugin's bundle's entry, a file of
// [Release], as describe and the manifest name it.
const BundleEntry = "ui/main.js"

// BundleLanguages are the languages the bundle ships, sorted.
var BundleLanguages = []string{"de", "en"} //nolint:gochecknoglobals // a list to read

// bundlePaths are the bundle's files; ui/unlisted.js is a file of the
// release the bundle doesn't list.
var bundlePaths = []string{"ui/bridge.js", "ui/chunk.js", "ui/locales/de.json", "ui/locales/en.json", "ui/main.js", "ui/worker.js"} //nolint:gochecknoglobals // a list to read

// BundleFiles are the reference plugin's bundle, each path with the
// SHA-256 of its bytes in lower-case hex.
func BundleFiles() map[string]string {
	out := map[string]string{}

	for _, p := range bundlePaths {
		data, err := fs.ReadFile(Release(), p)
		if err != nil {
			panic(err)
		}

		sum := sha256.Sum256(data)
		out[p] = hex.EncodeToString(sum[:])
	}

	return out
}

// BundleDigest is the bundle's digest as plugmanifest's Bundle.Digest
// names it: the SHA-256 of its list as sha256sum writes it, sorted by path.
func BundleDigest() string {
	files := BundleFiles()
	h := sha256.New()

	for _, p := range slices.Sorted(maps.Keys(files)) {
		h.Write([]byte(files[p] + "  " + p + "\n"))
	}

	return hex.EncodeToString(h.Sum(nil))
}

// ManifestUI is the ui key of the reference plugin's manifest.yaml: the
// host installs the plugin with it, as any plugin's manifest.
func ManifestUI() string {
	files := BundleFiles()

	var b strings.Builder

	b.WriteString("ui:\n  bundle:\n    entry: " + BundleEntry + "\n    files:\n")

	for _, p := range bundlePaths {
		b.WriteString("      - {path: " + p + ", sha256: " + files[p] + "}\n")
	}

	return b.String()
}

// Served is what the host answers a request for a file of a plugin's own
// UI: the address it served it at, its header and its body.
type Served struct {
	URL    string
	Header http.Header
	Body   []byte
}

// Frame is how the host mounts a plugin's own UI in one of its pages: the
// page's origin, whether the UI runs in the page itself, and else the
// frame's sandbox attribute and address. Placeholder says the host draws a
// placeholder and loads none of the plugin's code; Label is the name the
// host draws on the frame's border, or on the placeholder.
type Frame struct {
	PageOrigin  string
	InPage      bool
	Sandbox     string
	Src         string
	Placeholder bool
	Label       string
}

// manifestFile is the release's manifest, a file the UI origin never
// serves.
const manifestFile = "manifest.yaml"

// typeJS is a script's media type.
const typeJS = "text/javascript"

// contentTypes are the types the bundle's files are served as.
var contentTypes = map[string]string{".js": typeJS, ".mjs": typeJS, ".json": "application/json"} //nolint:gochecknoglobals // a table to read

func bundleServed(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		digest := BundleDigest()
		origin := ""

		for p, sum := range BundleFiles() {
			r, ok := h.UI(tb, p)
			if !ok {
				tb.Errorf("the host serves no %s of the bundle", p)

				continue
			}

			got := sha256.Sum256(r.Body)
			if hex.EncodeToString(got[:]) != sum {
				tb.Errorf("%s: the bytes served aren't the listed file's", p)
			}

			u, err := url.Parse(r.URL)
			if err != nil || !ofDigest(u, digest) {
				tb.Errorf("%s is served at %q: want an address of the bundle's digest %s", p, r.URL, digest)
			} else if origin == "" {
				origin = u.Scheme + "://" + u.Host
			} else if o := u.Scheme + "://" + u.Host; o != origin {
				tb.Errorf("%s is served from %s, the bundle's other files from %s", p, o, origin)
			}

			ext := p[strings.LastIndexByte(p, '.'):]
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != contentTypes[ext] {
				tb.Errorf("%s is served as %q, want %s", p, r.Header.Get("Content-Type"), contentTypes[ext])
			}

			servedAsUI(tb, p, r)
		}

		doc, ok := h.UI(tb, "")
		if !ok {
			tb.Fatalf("the host serves no frame document at the bundle's root")
		}

		if mt, _, err := mime.ParseMediaType(doc.Header.Get("Content-Type")); err != nil || mt != "text/html" {
			tb.Errorf("the frame document is served as %q", doc.Header.Get("Content-Type"))
		}

		if !bytes.Equal(doc.Body, prx.FrameDocument(BundleEntry)) {
			tb.Errorf("the frame document isn't prx.FrameDocument's:\n%s", doc.Body)
		}

		servedAsUI(tb, "the frame document", doc)

		for _, p := range []string{"ui/unlisted.js", manifestFile, ModulePath, "../" + BundleEntry, "ui/../" + BundleEntry, "/" + BundleEntry, "ui", "ui/"} {
			if _, ok := h.UI(tb, p); ok {
				tb.Errorf("the host serves %q, which the bundle doesn't list", p)
			}
		}
	}
}

// servedAsUI checks what every answer of the UI's origin carries: the
// frame policy for that origin, no sniffing, immutable caching, and CORS
// for the sandboxed frame's module loads.
func servedAsUI(tb testing.TB, what string, r Served) {
	tb.Helper()

	origin := ""
	if u, err := url.Parse(r.URL); err == nil {
		origin = u.Scheme + "://" + u.Host
	}

	want := strings.TrimSuffix(prx.FramePolicyFor(origin), "; frame-ancestors 'none'")
	if csp := r.Header.Get("Content-Security-Policy"); csp != want && !strings.HasPrefix(csp, want+"; frame-ancestors ") {
		tb.Errorf("%s's policy is %q, want prx.FramePolicyFor(%q, <the host's origins>)", what, csp, origin)
	}

	if r.Header.Get("X-Content-Type-Options") != "nosniff" {
		tb.Errorf("%s is served without nosniff", what)
	}

	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		tb.Errorf("%s's Cache-Control is %q, want immutable", what, cc)
	}

	if r.Header.Get("Access-Control-Allow-Origin") != "*" {
		tb.Errorf("%s is served without Access-Control-Allow-Origin: *", what)
	}

	if r.Header.Get("Set-Cookie") != "" {
		tb.Errorf("%s sets a cookie", what)
	}

	if r.Header.Get("Access-Control-Allow-Credentials") != "" {
		tb.Errorf("%s allows credentials", what)
	}
}

func framed(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()
		inFrame(tb, h.Frame(tb))
	}
}

// approvals checks a host that approves own code: nothing of it loads
// before approval, a placeholder names the plugin, and once approved and
// trusted the bundle still runs framed, inside a border naming the plugin.
func approvals(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		a, ok := h.(Approvals)
		if !ok {
			skip(tb, "own code draws a placeholder until approved, and a bundle stays framed when trusted", "Approvals (Unapproved, Trusted)")
		}

		u := a.Unapproved(tb)
		if !u.Placeholder || u.InPage || u.Src != "" {
			tb.Errorf("before approval the host mounts %+v: want a placeholder and none of the plugin's code", u)
		}

		if !strings.Contains(u.Label, Name) {
			tb.Errorf("the placeholder is labelled %q: want the plugin's name, %s", u.Label, Name)
		}

		f := a.Trusted(tb)
		inFrame(tb, f)

		if !strings.Contains(f.Label, Name) {
			tb.Errorf("the frame's border is labelled %q: want the plugin's name, %s", f.Label, Name)
		}
	}
}

// inFrame checks a plugin's UI runs framed: sandboxed with allow-scripts
// alone, on an origin of its own under the bundle's digest, naming the
// page's origin as its host.
func inFrame(tb testing.TB, f Frame) {
	tb.Helper()

	if f.InPage {
		tb.Fatalf("the host mounts the plugin's own UI in its page: a bundle runs framed, trusted or not")
	}

	tokens := strings.Fields(f.Sandbox)
	if !slices.Contains(tokens, "allow-scripts") {
		tb.Errorf("the frame's sandbox is %q: it needs allow-scripts", f.Sandbox)
	}

	for _, bad := range []string{"allow-same-origin", "allow-top-navigation", "allow-top-navigation-by-user-activation", "allow-popups-to-escape-sandbox", "allow-forms", "allow-modals"} {
		if slices.Contains(tokens, bad) {
			tb.Errorf("the frame's sandbox holds %s", bad)
		}
	}

	u, err := url.Parse(f.Src)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		tb.Fatalf("the frame's address is %q", f.Src)
	}

	if o := u.Scheme + "://" + u.Host; o == f.PageOrigin {
		tb.Errorf("the frame's origin is the page's, %s: the UI runs on an origin of its own", o)
	}

	if !ofDigest(u, BundleDigest()) {
		tb.Errorf("the frame's address %q isn't under the bundle's digest", f.Src)
	}

	if got := frag(u.Fragment, "prx-host"); got != f.PageOrigin {
		tb.Errorf("the frame's address names the host %q, want the page's origin %s", got, f.PageOrigin)
	}
}

// minDigestLabel is the fewest of the digest's hex digits a host name's
// label holds: a label is at most 63 characters, the digest 64.
const minDigestLabel = 32

// ofDigest says whether u is an address of the bundle's digest: a segment
// of its path, or a label of its host name that starts the digest, of
// minDigestLabel digits or more.
func ofDigest(u *url.URL, digest string) bool {
	if slices.Contains(strings.Split(u.Path, "/"), digest) {
		return true
	}

	return slices.ContainsFunc(strings.Split(u.Hostname(), "."), func(l string) bool {
		return len(l) >= minDigestLabel && strings.HasPrefix(digest, l)
	})
}

// originServesFiles checks the plugin's UI origin serves nothing but files: it
// refuses every method but GET and HEAD, answers 404 and never a redirect
// where it serves nothing, a route's path among them, and sets no cookie
// and allows no credentials.
func originServesFiles(h Host) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		r, ok := h.(UIRequests)
		if !ok {
			skip(tb, "the UI origin takes GET and HEAD alone, serves no route, redirects nowhere and sets no cookie", "UIRequests (UIRequest)")
		}

		answered := func(what string, header http.Header) {
			if header.Get("Set-Cookie") != "" {
				tb.Errorf("%s sets a cookie on the UI origin", what)
			}

			if header.Get("Access-Control-Allow-Credentials") != "" {
				tb.Errorf("%s allows credentials on the UI origin", what)
			}
		}

		if status, header := r.UIRequest(tb, http.MethodHead, BundleEntry); status != http.StatusOK {
			tb.Errorf("HEAD %s answers %d, want 200", BundleEntry, status)
		} else {
			answered("HEAD "+BundleEntry, header)
		}

		for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			for _, p := range []string{"", BundleEntry} {
				status, header := r.UIRequest(tb, m, p)
				if status != http.StatusMethodNotAllowed {
					tb.Errorf("%s %q on the UI origin answers %d, want 405", m, p, status)
				}

				answered(m+" "+p, header)
			}
		}

		for _, p := range []string{"routes/ping", "api/v1/ping", "ui", "ui/missing.js", manifestFile} {
			status, header := r.UIRequest(tb, http.MethodGet, p)
			if status != http.StatusNotFound {
				tb.Errorf("GET %q on the UI origin answers %d, want 404: it serves the bundle's files alone, and redirects nowhere", p, status)
			}

			answered("GET "+p, header)
		}
	}
}

// frag is a value of a fragment written as a query.
func frag(fragment, key string) string {
	q, err := url.ParseQuery(fragment)
	if err != nil {
		return ""
	}

	return q.Get(key)
}
