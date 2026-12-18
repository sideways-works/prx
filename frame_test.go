package prx_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

// The frame policy grants scripts, workers and fetches the UI's own origin
// alone, and every directive it names is one of these.
func TestTheFramePolicyGrantsTheUIsOriginAlone(t *testing.T) {
	want := map[string]string{
		"default-src": "'none'",
		"script-src":  "'self' 'wasm-unsafe-eval'",
		"worker-src":  "'self' blob:",
		"connect-src": "'self'",
		"style-src":   "'self'",
		"img-src":     "'self' data:",
		"font-src":    "'self'",
		"base-uri":    "'none'",
		"form-action": "'none'",
	}

	got := map[string]string{}

	for d := range strings.SplitSeq(prx.FramePolicy, "; ") {
		name, value, _ := strings.Cut(d, " ")
		got[name] = value
	}

	if len(got) != len(want) {
		t.Errorf("directives %v", got)
	}

	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s is %q, want %q", k, got[k], v)
		}
	}

	if p := prx.FramePolicyFor("https://forge.example"); p != prx.FramePolicy+"; frame-ancestors https://forge.example" {
		t.Errorf("for a host: %s", p)
	}

	if p := prx.FramePolicyFor(); !strings.HasSuffix(p, "; frame-ancestors 'none'") {
		t.Errorf("for no host: %s", p)
	}
}

// The browser client's copy of the policy is this one.
func TestTheBrowserClientsPolicyIsThisOne(t *testing.T) {
	data, err := os.ReadFile("js/src/bridge/policy.ts")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(strings.Join(strings.Fields(string(data)), " "), `"`+prx.FramePolicy+`"`) {
		t.Errorf("js/src/bridge/policy.ts doesn't hold prx.FramePolicy:\n%s", data)
	}
}

// The frame document loads the entry and holds no inline script.
func TestTheFrameDocumentLoadsTheEntry(t *testing.T) {
	doc := string(prx.FrameDocument(`web/main.js"><script>x</script>`))

	if strings.Count(doc, "<script") != 1 || !strings.Contains(doc, `src="web/main.js&#34;&gt;&lt;script&gt;x&lt;/script&gt;"`) {
		t.Errorf("the document:\n%s", doc)
	}

	if !slices.Contains([]string{`<!doctype html><html><head><meta charset="utf-8"><script type="module" src="web/main.js"></script></head><body></body></html>` + "\n"}, string(prx.FrameDocument("web/main.js"))) {
		t.Errorf("the document:\n%s", prx.FrameDocument("web/main.js"))
	}
}
