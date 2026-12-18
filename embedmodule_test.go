package prx_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/sideways-works/prx"
)

// A module is a script inside the release: relative, with no way out of it.
func TestAModulePathStaysInsideTheRelease(t *testing.T) {
	for p, ok := range map[string]bool{
		"web/graph.js":   true,
		"graph.mjs":      true,
		"../graph.js":    false,
		"web/../g.js":    false,
		"./graph.js":     false,
		"/abs/graph.js":  false,
		`web\graph.js`:   false,
		"web/graph.wasm": false,
		"":               false,
		"web/":           false,
	} {
		if err := prx.CheckModulePath(p); (err == nil) != ok || (err != nil && !errors.Is(err, prx.ErrModule)) {
			t.Errorf("%q: %v", p, err)
		}
	}
}

// The host serves a regular file of the release, reached through no link.
func TestAModuleIsARegularFileOfTheRelease(t *testing.T) {
	release := fstest.MapFS{"web/graph.js": {Data: []byte("customElements")}, "web/dir.js": {Mode: os.ModeDir}}

	if err := prx.CheckModule(release, "web/graph.js"); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{"web/none.js", "web/dir.js", "../web/graph.js"} {
		if err := prx.CheckModule(release, p); !errors.Is(err, prx.ErrModule) {
			t.Errorf("%q: %v", p, err)
		}
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "outside.js"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	rel := filepath.Join(dir, "release")
	if err := os.MkdirAll(rel, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(dir, "outside.js"), filepath.Join(rel, "graph.js")); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(dir, filepath.Join(rel, "up")); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{"graph.js", "up/outside.js"} {
		if err := prx.CheckModule(os.DirFS(rel), p); !errors.Is(err, prx.ErrModule) {
			t.Errorf("a link %q: %v", p, err)
		}
	}
}
