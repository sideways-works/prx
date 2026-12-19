package plugmanifest_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/plugkit/manifest"
	"go.yaml.in/yaml/v3"

	"github.com/sideways-works/prx/plugmanifest"
)

const sum = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" // sha256 of "test"

// The ui key takes a bundle: an entry among its files, each listed once
// with its digest, at a path inside the release.
func TestTheUIKeysCheck(t *testing.T) {
	check := plugmanifest.Extensions()[plugmanifest.KeyUI].Check
	file := func(p string) string { return "{path: " + p + ", sha256: " + sum + "}" }

	for _, c := range []struct{ text, says string }{
		{"ui: {bundle: {entry: web/main.js, files: [" + file("web/main.js") + ", " + file("web/locales/en.json") + "]}}", ""},
		{"ui: {bundle: {entry: main.mjs, files: [" + file("main.mjs") + "]}}", ""},
		{"ui: {bundle: {entry: web/main.js, files: [" + file("web/other.js") + "]}}", `entry "web/main.js" isn't among the files`},
		{"ui: {bundle: {entry: web/index.html, files: [" + file("web/index.html") + "]}}", "a script, ending in .js or .mjs"},
		{"ui: {bundle: {entry: a.js, files: [" + file("a.js") + ", " + file("../b.js") + "]}}", `"../b.js": a relative path`},
		{"ui: {bundle: {entry: a.js, files: [" + file("a.js") + ", " + file("/b.js") + "]}}", "a relative path"},
		{"ui: {bundle: {entry: a.js, files: [" + file("a.js") + ", " + file("web/./b.js") + "]}}", "a relative path"},
		{`ui: {bundle: {entry: a.js, files: [` + file("a.js") + `, {path: 'web\b.js', sha256: ` + sum + `}]}}`, "slash-separated"},
		{"ui: {bundle: {entry: a.js, files: [" + file("a.js") + ", " + file("a.js") + "]}}", "a.js is listed twice"},
		{"ui: {bundle: {entry: a.js, files: [{path: a.js, sha256: ABC}]}}", "64 lower-case hex digits"},
		{"ui: {bundle: {entry: a.js, files: []}}", "a list of 1 to 2000 files"},
		{"ui: {bundle: {files: [" + file("a.js") + "]}}", "no entry"},
		{"ui: {bundle: {entry: a.js, files: [{path: a.js}]}}", "64 lower-case hex digits"},
		{"ui: {bundle: {entry: a.js, files: [{path: a.js, sha256: " + sum + ", mode: x}]}}", "field mode not found: it takes path and sha256"},
		{"ui: {bundle: {entry: a.js, files: [" + file("a.js") + "]}, trusted: true}", "field trusted not found: it takes bundle"},
		{"ui: web/main.js", "ui: a mapping with bundle"},
	} {
		err := check(value(t, c.text, plugmanifest.KeyUI))

		switch {
		case c.says == "" && err != nil:
			t.Errorf("%s: %v", c.text, err)
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
			t.Errorf("%s: %v, want %q", c.text, err, c.says)
		}
	}
}

const ext = "name: x\nkind: extension\nprogram: x\nplatforms: [linux/amd64]\n" +
	"build: {image: \"busybox@sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4\", run: [\"true\"]}\n"

func bundleText(files ...string) string {
	var b strings.Builder

	b.WriteString("ui:\n  bundle:\n    entry: web/main.js\n    files:\n")

	for _, f := range files {
		b.WriteString("      - {path: " + f + ", sha256: " + sum + "}\n")
	}

	return b.String()
}

// The bundle's files go into the plugin's zip, and Read gives them with
// the languages beside the entry.
func TestReadGivesTheBundle(t *testing.T) {
	files := []string{"web/main.js", "web/chunk-1.js", "web/locales/en.json", "web/locales/pt-BR.json", "web/locales/de.json", "locales/fr.json", "web/x/locales/it.json"}

	m, err := manifest.ParseWith([]byte(ext+bundleText(files...)), plugmanifest.Extensions())
	if err != nil {
		t.Fatal(err)
	}

	if want := slices.Sorted(slices.Values(files)); !slices.Equal(m.ExtraFiles, want) {
		t.Errorf("the zip's files %v, want %v", m.ExtraFiles, want)
	}

	v, err := plugmanifest.Read(m.Kind, m.Extra, roles)
	if err != nil || v.UI.Bundle == nil {
		t.Fatalf("%+v %v", v.UI, err)
	}

	b := *v.UI.Bundle
	if b.Entry != "web/main.js" || len(b.Files) != len(files) {
		t.Errorf("the bundle %+v", b)
	}

	if got := b.Languages(); !slices.Equal(got, []string{"de", "en", "pt-BR"}) {
		t.Errorf("languages %v", got)
	}

	if f, ok := b.File("web/chunk-1.js"); !ok || f.SHA256 != sum {
		t.Errorf("web/chunk-1.js: %+v %v", f, ok)
	}

	if err := b.Agrees("web/main.js", []string{"pt-BR", "en", "de"}); err != nil {
		t.Error(err)
	}

	for _, c := range []struct {
		entry string
		langs []string
	}{{"web/other.js", []string{"de", "en", "pt-BR"}}, {"web/main.js", []string{"de", "en"}}, {"web/main.js", []string{"de", "en", "fr", "pt-BR"}}} {
		if err := b.Agrees(c.entry, c.langs); !errors.Is(err, plugmanifest.ErrBundle) {
			t.Errorf("describe %s %v agrees: %v", c.entry, c.langs, err)
		}
	}

	none, err := plugmanifest.Read("extension", map[string]yaml.Node{}, roles)
	if err != nil || none.UI.Bundle != nil {
		t.Errorf("no ui: %+v %v", none.UI, err)
	}
}

// The digest names the list, whatever its order, and changes with any
// file's bytes or path.
func TestTheDigestNamesTheList(t *testing.T) {
	a := plugmanifest.Bundle{Entry: "a.js", Files: []plugmanifest.BundleFile{{Path: "a.js", SHA256: sum}, {Path: "b.js", SHA256: strings.Repeat("0", 64)}}}
	b := plugmanifest.Bundle{Entry: "a.js", Files: []plugmanifest.BundleFile{a.Files[1], a.Files[0]}}

	want := sha256.Sum256([]byte(sum + "  a.js\n" + strings.Repeat("0", 64) + "  b.js\n"))
	if a.Digest() != hex.EncodeToString(want[:]) || b.Digest() != a.Digest() {
		t.Errorf("digests %s %s", a.Digest(), b.Digest())
	}

	c := plugmanifest.Bundle{Entry: "a.js", Files: []plugmanifest.BundleFile{a.Files[0], {Path: "c.js", SHA256: a.Files[1].SHA256}}}
	if c.Digest() == a.Digest() {
		t.Error("a renamed file keeps the digest")
	}

	// One file whose path holds a line of the list would read as a.
	forged := plugmanifest.Bundle{Entry: "a.js", Files: []plugmanifest.BundleFile{{Path: "a.js\n" + strings.Repeat("0", 64) + "  b.js", SHA256: sum}}}
	if forged.Digest() != a.Digest() {
		t.Fatal("the forged list should read as a's")
	}

	if err := plugmanifest.CheckBundlePath(forged.Files[0].Path); !errors.Is(err, plugmanifest.ErrBundle) {
		t.Errorf("a path with a line break: %v", err)
	}
}

// CheckBundle takes a release whose listed files are regular files of
// their digests, and refuses a missing file, other bytes, a directory and
// a symbolic link.
func TestCheckBundleReadsTheRelease(t *testing.T) {
	dir := t.TempDir()

	write := func(p, s string) string {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(full, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}

		h := sha256.Sum256([]byte(s))

		return hex.EncodeToString(h[:])
	}

	main := write("web/main.js", "import './chunk.js'")
	chunk := write("web/chunk.js", "export {}")
	write("elsewhere.js", "export {}")

	if err := os.Symlink(filepath.Join(dir, "elsewhere.js"), filepath.Join(dir, "web", "link.js")); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(dir, "web"), filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}

	bundle := func(files ...plugmanifest.BundleFile) plugmanifest.Bundle {
		return plugmanifest.Bundle{Entry: "web/main.js", Files: append([]plugmanifest.BundleFile{{Path: "web/main.js", SHA256: main}}, files...)}
	}

	release := os.DirFS(dir)
	if err := plugmanifest.CheckBundle(release, bundle(plugmanifest.BundleFile{Path: "web/chunk.js", SHA256: chunk})); err != nil {
		t.Fatal(err)
	}

	for name, b := range map[string]plugmanifest.Bundle{
		"other bytes":       bundle(plugmanifest.BundleFile{Path: "web/chunk.js", SHA256: main}),
		"a missing file":    bundle(plugmanifest.BundleFile{Path: "web/gone.js", SHA256: main}),
		"a directory":       bundle(plugmanifest.BundleFile{Path: "web", SHA256: main}),
		"a link":            bundle(plugmanifest.BundleFile{Path: "web/link.js", SHA256: chunk}),
		"a linked dir":      bundle(plugmanifest.BundleFile{Path: "linked/chunk.js", SHA256: chunk}),
		"a path outside it": bundle(plugmanifest.BundleFile{Path: "../x.js", SHA256: chunk}),
	} {
		if err := plugmanifest.CheckBundle(release, b); !errors.Is(err, plugmanifest.ErrBundle) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A plugin's own module runs in the page only when the operator allows
// trust and an admin trusts the plugin; its bundle and elements are
// always framed.
func TestAPluginsOwnCodeIsFramedUnlessATrustedModule(t *testing.T) {
	all := plugmanifest.Trust{Allowed: true, Plugin: true}

	for _, c := range []struct {
		t    plugmanifest.Trust
		own  plugmanifest.Own
		want plugmanifest.Placement
	}{
		{plugmanifest.Trust{}, plugmanifest.OwnModule, plugmanifest.InFrame},
		{plugmanifest.Trust{Plugin: true}, plugmanifest.OwnModule, plugmanifest.InFrame},
		{plugmanifest.Trust{Allowed: true}, plugmanifest.OwnModule, plugmanifest.InFrame},
		{all, plugmanifest.OwnModule, plugmanifest.InPage},
		{all, plugmanifest.OwnBundle, plugmanifest.InFrame},
		{all, plugmanifest.OwnElement, plugmanifest.InFrame},
		{all, "", plugmanifest.InFrame},
	} {
		if got := c.t.Place(c.own); got != c.want {
			t.Errorf("%+v, %q: %s, want %s", c.t, c.own, got, c.want)
		}
	}
}
