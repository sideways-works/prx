package lint

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

var errLoad = errors.New("lint: the packages don't load")

// Check runs the rules, pedantic ones too when pedantic, over the packages
// of patterns in the module at dir, with env for the go command, and
// answers what they found, each "file:line: message" with the file
// relative to dir, for those packages and the module's own they import. A
// plugin's build refuses what it finds; an extension's tests may run it
// too.
func Check(ctx context.Context, dir string, pedantic bool, env []string, patterns ...string) ([]string, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}

	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}

	cfg := &packages.Config{Context: ctx, Dir: dir, Env: env, Mode: packages.LoadAllSyntax | packages.NeedModule}

	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errLoad, err)
	}

	var broken []string

	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			broken = append(broken, e.Error())
		}
	})

	if len(broken) > 0 {
		return nil, fmt.Errorf("%w: %s", errLoad, strings.Join(broken, "; "))
	}

	a := Analyzer
	if pedantic {
		a = Pedantic
	}

	g, err := checker.Analyze([]*analysis.Analyzer{a}, pkgs, nil)
	if err != nil {
		return nil, fmt.Errorf("lint: %w", err)
	}

	// the packages of the patterns' own modules they import are checked
	// too; a workspace's other modules are not
	mods := map[string]bool{}

	for _, act := range g.Roots {
		if act.Package.Module != nil {
			mods[act.Package.Module.Path] = true
		}
	}

	var out []string

	for act := range g.All() {
		if act.Analyzer != a || act.Package.Module == nil || !mods[act.Package.Module.Path] {
			continue
		}

		if act.Err != nil {
			return nil, fmt.Errorf("lint: %s: %w", act.Package.PkgPath, act.Err)
		}

		for _, d := range act.Diagnostics {
			pos := act.Package.Fset.Position(d.Pos)

			name := pos.Filename
			if r, err := filepath.Rel(dir, name); err == nil && !strings.HasPrefix(r, "..") {
				name = filepath.ToSlash(r)
			}

			out = append(out, fmt.Sprintf("%s:%d: %s", name, pos.Line, d.Message))
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}
