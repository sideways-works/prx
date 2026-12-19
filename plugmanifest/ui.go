package plugmanifest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// KeyUI is the plugin's own UI: the bundle of files a host serves it from.
const KeyUI = "ui"

// UI is a plugin's own UI, read from its manifest's ui key:
//
//	ui:
//	  bundle:
//	    entry: web/main.js
//	    files:
//	      - {path: web/main.js, sha256: 9f86d0…}
//	      - {path: web/chunk-3a1f.js, sha256: …}
//	      - {path: web/locales/en.json, sha256: …}
//
// A plugin with a bundle runs its own code in the browser: a host mounts
// its UI in a sandboxed frame on an origin of its own, never in its pages,
// trusted or not ([Trust.Place]).
type UI struct {
	Bundle *Bundle
}

// Bundle is the files of a plugin's own UI, each with its digest, and the
// entry among them that a host's frame document loads.
type Bundle struct {
	Entry string
	Files []BundleFile
}

// BundleFile is one file of a bundle: its path inside the release and the
// SHA-256 of its bytes, in lower-case hex.
type BundleFile struct {
	Path   string
	SHA256 string
}

// ErrBundle is a bundle prx refuses.
var ErrBundle = errors.New("bundle")

// maxBundleFiles bounds a bundle's list.
const maxBundleFiles = 2000

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// CheckBundlePath says whether p may name a file of a bundle: a path
// inside the plugin's release, relative and slash-separated, with no "."
// or ".." element, as prx.CheckModulePath reads a module's, and no control
// character, which would let two lists read alike in the digest.
func CheckBundlePath(p string) error {
	if !fs.ValidPath(p) || p == "." || strings.Contains(p, `\`) {
		return fmt.Errorf("%w: %q: a relative path inside the release, slash-separated, with no . or .. element", ErrBundle, p)
	}

	if strings.ContainsFunc(p, unicode.IsControl) {
		return fmt.Errorf("%w: %q: no control character", ErrBundle, p)
	}

	return nil
}

// uiOf reads the ui key: a bundle alone. Trust is no key of the plugin's:
// the host's admin grants it.
func uiOf(n *yaml.Node) (UI, error) {
	var u UI

	err := fields(n, "ui: a mapping with bundle", []string{"bundle"}, func(_ string, v *yaml.Node) error {
		b, err := bundleOf(v)
		u.Bundle = &b

		return err
	})
	if err != nil {
		return UI{}, err
	}

	return u, nil
}

func bundleOf(n *yaml.Node) (Bundle, error) {
	var b Bundle

	err := fields(n, "bundle: a mapping with entry and files", []string{"entry", "files"}, func(k string, v *yaml.Node) error {
		if k == "entry" {
			s, err := scalar(v, "entry: the path of a script of the bundle")
			b.Entry = s

			return err
		}

		if v.Kind != yaml.SequenceNode || len(v.Content) == 0 || len(v.Content) > maxBundleFiles {
			return fmt.Errorf("line %d: files: a list of 1 to %d files, each {path, sha256}", v.Line, maxBundleFiles) //nolint:err113 // says what it takes
		}

		for _, f := range v.Content {
			var bf BundleFile

			err := fields(f, "a file: {path, sha256}", []string{"path", "sha256"}, func(k string, v *yaml.Node) error {
				s, err := scalar(v, k+": a string")
				if k == "path" {
					bf.Path = s
				} else {
					bf.SHA256 = s
				}

				return err
			})
			if err != nil {
				return err
			}

			b.Files = append(b.Files, bf)
		}

		return nil
	})
	if err != nil {
		return Bundle{}, err
	}

	return b, b.check()
}

// check says whether a bundle's list holds together: each path well formed
// and listed once with a digest, the entry a script among them.
func (b Bundle) check() error {
	seen := map[string]bool{}

	for _, f := range b.Files {
		if err := CheckBundlePath(f.Path); err != nil {
			return err
		}

		if !digest.MatchString(f.SHA256) {
			return fmt.Errorf("%w: %s: sha256 is 64 lower-case hex digits", ErrBundle, f.Path)
		}

		if seen[f.Path] {
			return fmt.Errorf("%w: %s is listed twice", ErrBundle, f.Path)
		}

		seen[f.Path] = true
	}

	switch {
	case b.Entry == "":
		return fmt.Errorf("%w: no entry", ErrBundle)
	case path.Ext(b.Entry) != ".js" && path.Ext(b.Entry) != ".mjs":
		return fmt.Errorf("%w: entry %q: a script, ending in .js or .mjs", ErrBundle, b.Entry)
	case !seen[b.Entry]:
		return fmt.Errorf("%w: entry %q isn't among the files", ErrBundle, b.Entry)
	}

	return nil
}

// uiFiles are the bundle's files, which go into the plugin's zip.
func uiFiles(n *yaml.Node) []string {
	u, err := uiOf(n)
	if err != nil || u.Bundle == nil {
		return nil
	}

	out := make([]string, 0, len(u.Bundle.Files))
	for _, f := range u.Bundle.Files {
		out = append(out, f.Path)
	}

	return out
}

// File is the listed file at p, the path relative to the bundle's root.
func (b Bundle) File(p string) (BundleFile, bool) {
	i := slices.IndexFunc(b.Files, func(f BundleFile) bool { return f.Path == p })
	if i < 0 {
		return BundleFile{}, false
	}

	return b.Files[i], true
}

// Digest names the bundle as a whole: the SHA-256, in lower-case hex, of
// its list as sha256sum writes it, sorted by path ("<sha256>  <path>\n"
// for each file). A host serves the bundle under a path of its own digest,
// so a new release is a new path and every file is immutable.
func (b Bundle) Digest() string {
	files := slices.SortedFunc(slices.Values(b.Files), func(x, y BundleFile) int { return strings.Compare(x.Path, y.Path) })

	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.SHA256 + "  " + f.Path + "\n"))
	}

	return hex.EncodeToString(h.Sum(nil))
}

var localeFile = regexp.MustCompile(`^locales/([a-z]{2,3}(?:-[A-Za-z0-9]{2,8})*)\.json$`)

// Languages are the languages the bundle ships words in, sorted: each a
// locales/<lang>.json in the entry's directory.
func (b Bundle) Languages() []string {
	dir := path.Dir(b.Entry)

	var out []string

	for _, f := range b.Files {
		rel := f.Path

		if dir != "." {
			var ok bool
			if rel, ok = strings.CutPrefix(f.Path, dir+"/"); !ok {
				continue
			}
		}

		if m := localeFile.FindStringSubmatch(rel); m != nil {
			out = append(out, m[1])
		}
	}

	slices.Sort(out)

	return out
}

// Agrees says whether describe's ui.bundle, its entry and languages,
// names this bundle: a host refuses a plugin whose two disagree.
func (b Bundle) Agrees(entry string, languages []string) error {
	if entry != b.Entry {
		return fmt.Errorf("%w: describe's entry %q isn't the manifest's %q", ErrBundle, entry, b.Entry)
	}

	if want := b.Languages(); !slices.Equal(slices.Sorted(slices.Values(languages)), want) {
		return fmt.Errorf("%w: describe's languages %v aren't the bundle's locales %v", ErrBundle, languages, want)
	}

	return nil
}

// CheckBundle says whether release, the plugin's release as the host
// unpacked it after checking its checksum, holds b: each listed file a
// regular file reached through no symbolic link, its bytes of the listed
// digest. Links are seen only when release implements [fs.ReadLinkFS], as
// [os.DirFS] does. A host refuses a plugin that fails it at install, and
// serves the listed files alone.
func CheckBundle(release fs.FS, b Bundle) error {
	if err := b.check(); err != nil {
		return err
	}

	for _, f := range b.Files {
		if err := regular(release, f.Path); err != nil {
			return err
		}

		data, err := fs.ReadFile(release, f.Path)
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrBundle, f.Path, err)
		}

		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			return fmt.Errorf("%w: %s: its bytes aren't of the listed sha256", ErrBundle, f.Path)
		}
	}

	return nil
}

// regular says whether p is a regular file of release, with no symbolic
// link on its way.
func regular(release fs.FS, p string) error {
	parts := strings.Split(p, "/")

	for i := range parts {
		info, err := fs.Lstat(release, strings.Join(parts[:i+1], "/"))
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrBundle, p, err)
		}

		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("%w: %s: a symbolic link on its way", ErrBundle, p)
		case i == len(parts)-1 && !info.Mode().IsRegular():
			return fmt.Errorf("%w: %s: no regular file", ErrBundle, p)
		}
	}

	return nil
}

// Trust is whether a host may mount a plugin's own module in its pages:
// the operator allows trust install-wide (Allowed), and an admin trusts
// this plugin, after a confirmation that says it then runs as the viewer
// (Plugin). Without both, the module runs framed. A plugin's bundle and
// its elements run framed whatever the trust.
type Trust struct {
	Allowed bool
	Plugin  bool
}

// Placement is where a host mounts a plugin's own UI.
type Placement string

// The placements.
const (
	// InFrame is a frame sandboxed with allow-scripts alone (no
	// allow-same-origin), on an origin of the plugin's UI, reaching the
	// host through the bridge alone.
	InFrame Placement = "frame"
	// InPage is the host's own page, as the viewer: a trusted plugin's
	// module alone.
	InPage Placement = "page"
)

// Own is a kind of a plugin's own code in the browser.
type Own string

// The kinds of own code.
const (
	// OwnBundle is the UI of ui.bundle.
	OwnBundle Own = "bundle"
	// OwnElement is an element the plugin's bundle defines (describe's
	// ui.elements), in a page (prx.Element) or at a mount point.
	OwnElement Own = "element"
	// OwnModule is an element of the module describe names as ui.module:
	// embedded in a described page (prx.Embed), or mounted by the host at
	// one of its points, as a panel or as a page of its own.
	OwnModule Own = "module"
)

// Place is where the host mounts a plugin's own code of kind own: a
// bundle and an element always framed, a module framed unless the
// operator allows trust and an admin trusts the plugin. Trust is a tier a
// host may leave out; one that does frames every kind.
func (t Trust) Place(own Own) Placement {
	if own == OwnModule && t.Allowed && t.Plugin {
		return InPage
	}

	return InFrame
}
