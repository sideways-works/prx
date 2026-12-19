// Package bundlescan reads a plugin's own code for the browser (its UI
// bundle, its module) and says which browser APIs it uses that reach past
// the box a host draws it in: the network, storage, cookies, code made from
// strings, scripts loaded at run time, messages to other windows outside
// prx's bridge, and service workers.
//
// What it answers is advice for the admin who approves the code, shown at
// install, never a verdict: code can hide what it uses (a name built from
// strings, a global reached through an alias), so a clean scan proves
// nothing, and a use found may be harmless where the host frames the code.
// It reads the source as tokens, without running it, and needs nothing
// beyond the standard library.
package bundlescan

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kind is what a use reaches. Hosts show each kind in their reader's
// language, so a kind is a code, never words.
type Kind string

// The kinds.
const (
	// Network is a request or a connection: fetch, XMLHttpRequest,
	// WebSocket, EventSource, sendBeacon, WebRTC, WebTransport.
	Network Kind = "network"
	// Storage is data kept in the browser: localStorage, sessionStorage,
	// IndexedDB, the Cache API.
	Storage Kind = "storage"
	// Cookies is document.cookie or the cookie store.
	Cookies Kind = "cookies"
	// CodeFromStrings is code made from a string: eval, Function, a
	// timer given a string.
	CodeFromStrings Kind = "code-from-strings"
	// DynamicImport is a script loaded at run time: import(), importScripts.
	DynamicImport Kind = "dynamic-import"
	// Messages is postMessage to another window (a parent, the top, an
	// opener, a message's source, a frame's window), outside the bridge.
	Messages Kind = "messages"
	// ServiceWorker is a service worker registered or reached.
	ServiceWorker Kind = "service-worker"
)

// Kinds are every kind, in the order a host lists them.
var Kinds = []Kind{Network, Storage, Cookies, CodeFromStrings, DynamicImport, Messages, ServiceWorker} //nolint:gochecknoglobals // a list to read

// MaxPlaces bounds the places a finding keeps; Count still counts them all.
const MaxPlaces = 5

// Finding is one API one file uses: the API's name, as code names it
// ("fetch", "postMessage"), its kind, how many times, and the first places.
type Finding struct {
	Path   string  `json:"path"`
	API    string  `json:"api"`
	Kind   Kind    `json:"kind"`
	Count  int     `json:"count"`
	Places []Place `json:"places"`
}

// Place is where a use is: its byte offset in the file, its line (a
// bundle's minified line is long, so the offset is what finds it) and a
// short excerpt around it.
type Place struct {
	Offset  int    `json:"offset"`
	Line    int    `json:"line"`
	Excerpt string `json:"excerpt"`
}

// Advice is what a scan found: each file's uses, by path and in the
// order of [Kinds], and whether the code holds prx's bridge.
type Advice struct {
	Findings []Finding `json:"findings"`
	// Bridge says the code holds prx's bridge, whose own message to the
	// host is not counted.
	Bridge bool `json:"bridge"`
}

// Kinds are the kinds the advice found, in the order of [Kinds].
func (a Advice) Kinds() []Kind {
	var out []Kind

	for _, k := range Kinds {
		if slices.ContainsFunc(a.Findings, func(f Finding) bool { return f.Kind == k }) {
			out = append(out, k)
		}
	}

	return out
}

// scripts are the extensions of the files Scan reads.
var scripts = []string{".js", ".mjs", ".cjs"} //nolint:gochecknoglobals // a list to read

// Scan reads the scripts among paths in fsys (".js", ".mjs", ".cjs"; other
// files, such as locales and WebAssembly, are skipped) and answers what
// they use. Pass the release the host verified and the files its bundle
// lists, and the module describe names.
func Scan(fsys fs.FS, paths []string) (Advice, error) {
	var a Advice

	for _, p := range slices.Sorted(slices.Values(paths)) {
		if !slices.Contains(scripts, path.Ext(p)) {
			continue
		}

		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return Advice{}, fmt.Errorf("bundlescan: %w", err)
		}

		found, bridge := ScanSource(p, src)
		a.Findings = append(a.Findings, found...)
		a.Bridge = a.Bridge || bridge
	}

	return a, nil
}

// ScanSource answers what one script, at path p, uses, in the order of
// [Kinds], and whether it holds prx's bridge.
func ScanSource(p string, src []byte) (found []Finding, bridge bool) {
	toks := lex(src)
	byAPI := map[string]*Finding{}

	for i := range toks {
		api, kind, ok := use(toks, i)
		if api == bridgeHello {
			bridge = true

			continue
		}

		if !ok {
			continue
		}

		f := byAPI[api]
		if f == nil {
			f = &Finding{Path: p, API: api, Kind: kind}
			byAPI[api] = f
		}

		f.Count++
		if len(f.Places) < MaxPlaces {
			f.Places = append(f.Places, place(src, toks[i].off))
		}
	}

	for _, k := range Kinds {
		for _, api := range sortedKeys(byAPI) {
			if byAPI[api].Kind == k {
				found = append(found, *byAPI[api])
			}
		}
	}

	return found, bridge
}

func sortedKeys(m map[string]*Finding) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// bridgeHello names the bridge's own message to the host in use's answer.
const bridgeHello = "\x00bridge"

// globals are the names a global is reached through.
var globals = []string{"window", "self", "globalThis"} //nolint:gochecknoglobals // a list to read

// windows are the names of another window a message reaches.
var windows = []string{"parent", "top", "opener", "source", "contentWindow"} //nolint:gochecknoglobals // a list to read

// The APIs found by their name alone, reached as a global.
var globalAPIs = map[string]Kind{ //nolint:gochecknoglobals // a table to read
	"XMLHttpRequest":    Network,
	"WebSocket":         Network,
	"EventSource":       Network,
	"RTCPeerConnection": Network,
	"WebTransport":      Network,
	"localStorage":      Storage,
	"sessionStorage":    Storage,
	"indexedDB":         Storage,
	"cookieStore":       Cookies,
}

// use says whether toks[i] is a use of an API, and which.
func use(toks []token, i int) (api string, kind Kind, ok bool) {
	t := toks[i]
	if t.kind != tIdent || isKey(toks, i) {
		return "", "", false
	}

	member := punct(toks, i-1, ".")
	global := !member || ident(toks, i-2, globals...) && !punct(toks, i-3, ".")
	call := punct(toks, i+1, "(")

	if k, ok := globalAPIs[t.text]; ok && global {
		return t.text, k, true
	}

	if t.text == "postMessage" {
		return postMessage(toks, i, member && call)
	}

	return named(toks, i, member, global, call)
}

// named says whether toks[i] is a use of an API that its name, where it
// stands and whether it is called tell.
func named(toks []token, i int, member, global, call bool) (api string, kind Kind, ok bool) {
	t := toks[i]

	switch t.text {
	case "fetch", "eval", "importScripts":
		if global && call {
			return t.text, map[string]Kind{"fetch": Network, "eval": CodeFromStrings, "importScripts": DynamicImport}[t.text], true
		}
	case "sendBeacon":
		if member && call {
			return t.text, Network, true
		}
	case "caches":
		if global && punct(toks, i+1, ".") {
			return t.text, Storage, true
		}
	case "cookie":
		if member {
			return "document.cookie", Cookies, true
		}
	case "Function":
		if global && (call || ident(toks, i-1, "new")) {
			return t.text, CodeFromStrings, true
		}
	case "setTimeout", "setInterval":
		if global && call && i+2 < len(toks) && (toks[i+2].kind == tString || toks[i+2].kind == tTemplate) {
			return t.text + "(string)", CodeFromStrings, true
		}
	case "import":
		if !member && call {
			return "import()", DynamicImport, true
		}
	case "serviceWorker":
		return t.text, ServiceWorker, true
	}

	return "", "", false
}

// postMessage says whether toks[i], a call of postMessage, sends to
// another window outside the bridge: the bridge's hello to the host is
// an object whose first key is prx.
func postMessage(toks []token, i int, call bool) (string, Kind, bool) {
	if !call || !ident(toks, i-2, windows...) {
		return "", "", false
	}

	if punct(toks, i+2, "{") && i+4 < len(toks) && unquote(toks[i+3]) == "prx" && punct(toks, i+4, ":") {
		return bridgeHello, "", false
	}

	return "postMessage", Messages, true
}

// isKey says whether toks[i] is an object literal's key or a declared
// method's name, not a use.
func isKey(toks []token, i int) bool {
	return punct(toks, i+1, ":") && (punct(toks, i-1, "{") || punct(toks, i-1, ","))
}

func punct(toks []token, i int, s string) bool {
	return i >= 0 && i < len(toks) && toks[i].kind == tPunct && toks[i].text == s
}

func ident(toks []token, i int, names ...string) bool {
	return i >= 0 && i < len(toks) && toks[i].kind == tIdent && slices.Contains(names, toks[i].text)
}

// unquote is an identifier's name, or a string literal's content.
func unquote(t token) string {
	if t.kind == tString && len(t.text) >= 2 {
		return t.text[1 : len(t.text)-1]
	}

	return t.text
}

// excerptSide bounds an excerpt's bytes on each side of a use.
const excerptSide = 40

func place(src []byte, off int) Place {
	start := max(0, off-excerptSide)
	if nl := bytes.LastIndexByte(src[start:off], '\n'); nl >= 0 {
		start += nl + 1
	}

	end := min(len(src), off+excerptSide)
	if nl := bytes.IndexByte(src[off:end], '\n'); nl >= 0 {
		end = off + nl
	}

	for start < off && !utf8.RuneStart(src[start]) {
		start++
	}

	for end > off && end < len(src) && !utf8.RuneStart(src[end]) {
		end--
	}

	return Place{
		Offset:  off,
		Line:    bytes.Count(src[:off], []byte{'\n'}) + 1,
		Excerpt: strings.TrimSpace(strings.ToValidUTF8(string(src[start:end]), "")),
	}
}
