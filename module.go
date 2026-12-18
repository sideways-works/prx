package prx

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// ErrModule is a module path refused: not a file of the plugin's release
// that a host may serve as a script.
var ErrModule = errors.New("prx: module")

// CheckModulePath says whether p may name the module of a plugin's own
// elements ([Embed]): a path inside the plugin's release, relative and
// slash-separated, with no "." or ".." element, ending in .js or .mjs.
func CheckModulePath(p string) error {
	switch {
	case !fs.ValidPath(p) || p == "." || strings.Contains(p, `\`):
		return fmt.Errorf("%w: %q: a relative path inside the release, slash-separated, with no . or .. element", ErrModule, p)
	case path.Ext(p) != ".js" && path.Ext(p) != ".mjs":
		return fmt.Errorf("%w: %q: a script, ending in .js or .mjs", ErrModule, p)
	default:
		return nil
	}
}

// CheckModule says whether p names a module the host may serve from
// release, the plugin's release as it unpacked it: a path CheckModulePath
// takes, a regular file reached through no symbolic link. Links are seen
// only when release implements [fs.ReadLinkFS], as [os.DirFS] does: on
// any other, [fs.Lstat] is [fs.Stat], which follows them.
func CheckModule(release fs.FS, p string) error {
	if err := CheckModulePath(p); err != nil {
		return err
	}

	parts := strings.Split(p, "/")

	for i := range parts {
		info, err := fs.Lstat(release, strings.Join(parts[:i+1], "/"))
		if err != nil {
			return fmt.Errorf("%w: %q: %w", ErrModule, p, err)
		}

		last := i == len(parts)-1

		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("%w: %q: a symbolic link on its way", ErrModule, p)
		case last && !info.Mode().IsRegular():
			return fmt.Errorf("%w: %q: no regular file", ErrModule, p)
		}
	}

	return nil
}
