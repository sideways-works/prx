package prx

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
)

// FramePolicy is the Content-Security-Policy of a plugin's own UI, written
// with 'self' for the UI's own origin: scripts, workers and fetches from
// there alone, WebAssembly compiled there, and nothing else. A host sends
// [FramePolicyFor] with every file of the UI and with its frame document. A worker starts from a blob, as a sandboxed frame's opaque
// origin can start no worker from an address. Styles come from the
// bundle's files and from scripts (constructed style sheets and the CSSOM);
// inline style elements and attributes are refused.
const FramePolicy = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; " +
	"worker-src 'self' blob:; connect-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"font-src 'self'; base-uri 'none'; form-action 'none'"

// FramePolicyFor is FramePolicy for a UI served from origin, written
// scheme://host[:port], that only pages of ancestors, the host's own
// origins, may frame. origin stands beside each 'self': WebKit matches
// 'self' in a sandboxed frame against the frame's opaque origin, so it
// would refuse the UI its own fetches and workers.
func FramePolicyFor(origin string, ancestors ...string) string {
	p := strings.ReplaceAll(FramePolicy, "'self'", "'self' "+origin)
	if len(ancestors) == 0 {
		return p + "; frame-ancestors 'none'"
	}

	return p + "; frame-ancestors " + strings.Join(ancestors, " ")
}

// FrameDocument is the document a host serves at the root of a plugin's
// bundle, beside its files: it loads the bundle's entry, a path relative
// to that root, and holds no inline script.
func FrameDocument(entry string) []byte {
	return []byte(`<!doctype html><html><head><meta charset="utf-8"><script type="module" src="` +
		html.EscapeString(entry) + `"></script></head><body></body></html>` + "\n")
}

// BundleInfo is what describe says of a plugin's own UI bundle: its entry,
// a script of the bundle the manifest lists (ui.bundle), and the languages
// it ships words in, each a locales/<lang>.json beside the entry.
type BundleInfo struct {
	Entry     string   `json:"entry"`
	Languages []string `json:"languages,omitempty"`
}

// ErrBundle is a bundle describe can't name.
var ErrBundle = errors.New("prx: bundle")

// language is a language's tag as a locale file names it.
var language = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Check says whether b names an entry and languages a host can take.
func (b BundleInfo) Check() error {
	if err := CheckModulePath(b.Entry); err != nil {
		return fmt.Errorf("%w: entry: %w", ErrBundle, err)
	}

	for _, l := range b.Languages {
		if !language.MatchString(l) {
			return fmt.Errorf("%w: language %q: a tag such as en or pt-BR", ErrBundle, l)
		}
	}

	if !slices.IsSorted(b.Languages) || len(slices.Compact(slices.Clone(b.Languages))) != len(b.Languages) {
		return fmt.Errorf("%w: languages: each once, sorted", ErrBundle)
	}

	return nil
}
