package bundlescan_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sideways-works/prx/lint/bundlescan"
)

// apis are the APIs a script uses, as the scan names them.
func apis(src string) []string {
	found, _ := bundlescan.ScanSource("a.js", []byte(src))

	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, f.API)
	}

	slices.Sort(out)

	return out
}

func TestUses(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"fetch", `const r = await fetch("/x")`, []string{"fetch"}},
		{"fetch through a global", `window.fetch(u); globalThis.fetch(u)`, []string{"fetch"}},
		{"a method named fetch", `store.fetch(id); this.fetch()`, nil},
		{"requests and sockets", `new XMLHttpRequest(); new WebSocket(u); new EventSource(u); new RTCPeerConnection(); navigator.sendBeacon(u, d)`,
			[]string{"EventSource", "RTCPeerConnection", "WebSocket", "XMLHttpRequest", "sendBeacon"}},
		{"storage", `localStorage.setItem("a", 1); window.sessionStorage.clear(); indexedDB.open("d"); caches.open("c")`,
			[]string{"caches", "indexedDB", "localStorage", "sessionStorage"}},
		{"cookies", `document.cookie = "a=1"; cookieStore.get("a")`, []string{"cookieStore", "document.cookie"}},
		{"code from strings", `eval(s); new Function("a", s); Function(s)(); setTimeout("go()", 1)`,
			[]string{"Function", "eval", "setTimeout(string)"}},
		{"a timer given a function", `setTimeout(() => go(), 1); x instanceof Function`, nil},
		{"dynamic import", `const m = await import("./m.js"); importScripts("w.js"); const u = import.meta.url`,
			[]string{"import()", "importScripts"}},
		{"service worker", `navigator.serviceWorker.register("/sw.js")`, []string{"serviceWorker"}},
		{"a message to the parent", `window.parent.postMessage({a: 1}, "*"); e.source.postMessage(x)`, []string{"postMessage"}},
		{"a message on a port or to a worker", `port.postMessage(m); worker.postMessage(m)`, nil},
		{"the bridge's hello", `const hello = "prx-bridge-hello"; win.parent.postMessage({ prx: hello, v: 1, nonce }, origin)`, nil},
		{"minified", `function n(e){return fetch(e).then(t=>t.json())}let r=new WebSocket(o);e.parent.postMessage({x:1},"*")`,
			[]string{"WebSocket", "fetch", "postMessage"}},
		{"in comments", "// fetch(u)\n/* new WebSocket(u); eval(s) */ ok()", nil},
		{"in strings", `log("fetch(u)", 'eval(s)'); const k = "localStorage"`, nil},
		{"in a template's text", "msg(`call fetch(u) or eval(s)`)", nil},
		{"in a template's expression", "msg(`got ${await fetch(u)} and ${ {a: eval(s)}.a }`)", []string{"eval", "fetch"}},
		{"in a regular expression", `const re = /fetch\(|eval\(/g; if (/[/]eval(/.test(s)) ok()`, nil},
		{"after a division", `const h = w / 2; fetch(u) / 3`, []string{"fetch"}},
		{"an object's key", `const o = {fetch: 1, eval: 2, localStorage: 3}`, nil},
		{"optional chaining", `window?.fetch?.(u); e?.parent?.postMessage(m)`, []string{"fetch", "postMessage"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := apis(c.src); !slices.Equal(got, c.want) {
				t.Errorf("found %v, want %v", got, c.want)
			}
		})
	}
}

func TestFindings(t *testing.T) {
	src := "a();\nfetch(u); fetch(v)\n" + `window.parent.postMessage({ prx: hello }, o); localStorage.x = 1`

	found, bridge := bundlescan.ScanSource("web/main.js", []byte(src))
	if !bridge {
		t.Errorf("the bridge's hello isn't seen")
	}

	if len(found) != 2 {
		t.Fatalf("found %+v", found)
	}

	f := found[0]
	if f.Path != "web/main.js" || f.API != "fetch" || f.Kind != bundlescan.Network || f.Count != 2 || len(f.Places) != 2 {
		t.Errorf("fetch is %+v", f)
	}

	if p := f.Places[1]; p.Line != 2 || p.Offset != 15 || p.Excerpt != "fetch(u); fetch(v)" {
		t.Errorf("the second fetch is at %+v", p)
	}

	if found[1].Kind != bundlescan.Storage {
		t.Errorf("found storage second, in the kinds' order: %+v", found[1])
	}
}

func TestPlacesAreBounded(t *testing.T) {
	src := strings.Repeat("fetch(u);", bundlescan.MaxPlaces+3)

	found, _ := bundlescan.ScanSource("a.js", []byte(src))
	if len(found) != 1 || found[0].Count != bundlescan.MaxPlaces+3 || len(found[0].Places) != bundlescan.MaxPlaces {
		t.Errorf("found %+v", found)
	}
}

func TestScan(t *testing.T) {
	fsys := fstest.MapFS{
		"ui/main.js":         {Data: []byte(`import("./chunk.js")`)},
		"ui/chunk.mjs":       {Data: []byte(`document.cookie`)},
		"ui/locales/en.json": {Data: []byte(`{"fetch": "fetch(u)"}`)},
		"ui/worker.wasm":     {Data: []byte("fetch(u)")},
	}

	a, err := bundlescan.Scan(fsys, []string{"ui/main.js", "ui/locales/en.json", "ui/worker.wasm", "ui/chunk.mjs"})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := a.Kinds(), []bundlescan.Kind{bundlescan.Cookies, bundlescan.DynamicImport}; !slices.Equal(got, want) {
		t.Errorf("kinds %v, want %v", got, want)
	}

	if a.Findings[0].Path != "ui/chunk.mjs" || a.Findings[1].Path != "ui/main.js" {
		t.Errorf("findings %+v, want them by path", a.Findings)
	}

	if _, err := bundlescan.Scan(fsys, []string{"ui/missing.js"}); err == nil {
		t.Errorf("a missing file scans")
	}
}

func TestAnExcerptStaysWhole(t *testing.T) {
	src := "const ü = 'ääääääääääääääääääääääääääääää'; fetch(u) // ööööööööööööööööööööööööööö"

	found, _ := bundlescan.ScanSource("a.js", []byte(src))
	if len(found) != 1 {
		t.Fatalf("found %+v", found)
	}

	for _, r := range found[0].Places[0].Excerpt {
		if r == '\uFFFD' {
			t.Fatalf("the excerpt %q splits a character", found[0].Places[0].Excerpt)
		}
	}
}
