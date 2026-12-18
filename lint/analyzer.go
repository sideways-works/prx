package lint

import (
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// ServerOnly are the packages code that may run in the browser can't use:
// a database, the network and other programs. A host's client package
// says it is one with a [ServerOnlyMark] comment.
var ServerOnly = []string{
	"database/sql", "database/sql/driver", "net", "net/http", "net/http/httputil", "net/rpc", "net/smtp", "crypto/tls", "os/exec",
}

// ServerOnlyMark is the comment, on a line of its own in one of its files,
// that makes a package server code as a whole: a host's client, which
// asks the host for its data.
const ServerOnlyMark = "//prx:server-only"

// split are packages whose server parts a browser's build leaves out by
// their build constraints: they count as the browser's.
var split = []string{UIPath, PluginPath}

// serverPackage is a package code in the browser can't use, and the
// shortest chain of imports that makes it one.
// Marked says the package marked itself with [ServerOnlyMark].
type serverPackage struct {
	Chain  []string
	Marked bool
}

func (*serverPackage) AFact() {}

func (f *serverPackage) String() string { return strings.Join(f.Chain, " imports ") }

// serverObject marks an exported declaration of a UI package that only
// server code reaches there and that uses server code, with what it uses,
// for the packages that import it.
type serverObject struct{ Chain []string }

func (*serverObject) AFact() {}

func (f *serverObject) String() string { return strings.Join(f.Chain, " uses ") }

// serverFunction marks a server function, for the packages that call it.
type serverFunction struct{}

func (*serverFunction) AFact() {}

func (*serverFunction) String() string { return "server function" }

// Analyzer keeps an extension's UI code where it can run: the default
// rules.
var Analyzer = newAnalyzer("prx", false)

// Pedantic adds that every function of a UI package says where it runs.
var Pedantic = newAnalyzer("prxpedantic", true)

func newAnalyzer(name string, pedantic bool) *analysis.Analyzer {
	doc := "prx keeps an extension's UI code where it can run: server functions return prx.Future, " +
		"take what JSON encodes and hold no state; prx.UseDependency, a host's client, the secrets and server-only packages " +
		"stay in server code"
	if pedantic {
		doc += "; every function of a UI package says where it runs, with // prx:use-server or // prx:use-client"
	}

	a := &analysis.Analyzer{
		Name:       name,
		Doc:        doc,
		URL:        "https://github.com/sideways-works/prx/blob/main/docs/linter.md",
		FactTypes:  []analysis.Fact{new(serverPackage), new(serverObject), new(serverFunction)},
		ResultType: reflect.TypeFor[int](),
	}

	// as go vet's tool, -prx.pedantic asks for the pedantic rules
	asked := a.Flags.Bool("pedantic", false, "every function of a UI package says where it runs")
	a.Run = func(pass *analysis.Pass) (any, error) { return run(pass, pedantic || *asked) }

	return a
}

// run reports what the rules find, and answers how many server functions
// the package has.
func run(pass *analysis.Pass, pedantic bool) (any, error) {
	files := own(pass)

	if marked(files) {
		pass.ExportPackageFact(&serverPackage{Chain: []string{pass.Pkg.Path()}, Marked: true})

		return 0, nil
	}

	uiPkg := imports(pass.Pkg, UIPath) || imports(pass.Pkg, PluginPath)

	// a UI package says where each declaration runs; any other is the
	// server's as a whole once it brings server code
	if !uiPkg {
		markPackage(pass, files)
	}

	funcs, probs := ServerFuncs(pass.Fset, files, pass.TypesInfo)
	for _, p := range probs {
		pass.Report(analysis.Diagnostic{Pos: p.Pos, Message: p.Message})
	}

	for _, sf := range funcs {
		pass.ExportObjectFact(sf.Func, new(serverFunction))
	}

	if !uiPkg {
		return len(funcs), nil
	}

	c := regionsOf(pass.Fset, files, pass.TypesInfo, pass.Pkg)
	markObjects(pass, c)

	for _, f := range files {
		clientUses(pass, c, f)

		if pedantic {
			pedanticFile(pass, c, f)
		}
	}

	return len(funcs), nil
}

// own are the package's files that aren't generated or tests.
func own(pass *analysis.Pass) []*ast.File {
	var out []*ast.File

	for _, f := range pass.Files {
		name := pass.Fset.Position(f.Pos()).Filename
		if strings.HasSuffix(name, "_test.go") || ast.IsGenerated(f) {
			continue
		}

		out = append(out, f)
	}

	return out
}

// marked says whether one of the files carries [ServerOnlyMark].
func marked(files []*ast.File) bool {
	for _, f := range files {
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				if c.Text == ServerOnlyMark {
					return true
				}
			}
		}
	}

	return false
}

// markedPackage says whether pkg marked itself server-only.
func markedPackage(pass *analysis.Pass, pkg *types.Package) bool {
	var f serverPackage

	return pass.ImportPackageFact(pkg, &f) && f.Marked
}

func imports(pkg *types.Package, path string) bool {
	return slices.ContainsFunc(pkg.Imports(), func(p *types.Package) bool { return p.Path() == path })
}

// markPackage says whether the package is one the browser can't use: it
// is one, imports one, or uses what a UI package marked as server code.
func markPackage(pass *analysis.Pass, files []*ast.File) {
	path := pass.Pkg.Path()
	if slices.Contains(split, path) {
		return
	}

	if slices.Contains(ServerOnly, path) {
		pass.ExportPackageFact(&serverPackage{Chain: []string{path}})

		return
	}

	var best []string

	for _, imp := range pass.Pkg.Imports() {
		var f serverPackage
		if pass.ImportPackageFact(imp, &f) && (best == nil || len(f.Chain) < len(best)) {
			best = f.Chain
		}
	}

	if best == nil {
		best = usedServerObject(pass, files)
	}

	if best != nil {
		pass.ExportPackageFact(&serverPackage{Chain: append([]string{path}, best...)})
	}
}

// usedServerObject names the first server code of a UI package the files
// use, with what it uses; nil when they use none.
func usedServerObject(pass *analysis.Pass, files []*ast.File) []string {
	var found []string

	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if found != nil || !ok {
				return found == nil
			}

			obj := origin(pass.TypesInfo.Uses[id])

			var so serverObject
			if obj != nil && obj.Pkg() != nil && obj.Pkg() != pass.Pkg && pass.ImportObjectFact(obj, &so) {
				found = []string{obj.Pkg().Path() + " (" + so.String() + ")"}
			}

			return true
		})
	}

	return found
}

// clientUses reports server code used where the browser may run it: each
// server-only package once a declaration.
func clientUses(pass *analysis.Pass, c *code, f *ast.File) {
	for _, d := range f.Decls {
		clientUsesIn(pass, c, d)
	}
}

func clientUsesIn(pass *analysis.Pass, c *code, d ast.Decl) {
	reported := map[string]bool{}

	ast.Inspect(d, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || c.inServer(id.Pos()) {
			return true
		}

		obj := origin(pass.TypesInfo.Uses[id])
		if obj == nil || obj.Pkg() == nil || obj.Pkg() == pass.Pkg {
			return true
		}

		path := obj.Pkg().Path()

		var so serverObject

		switch {
		case path == UIPath && obj.Name() == "UseDependency":
			pass.Reportf(id.Pos(), "prx.UseDependency is server code: use it in a UseServer body or a server function")
		case path == PluginPath && (obj.Name() == "Secrets" || obj.Name() == "Secret"):
			pass.Reportf(id.Pos(), "the plugin's secrets (%s) are server code: read them in a plugin.Provide constructor or a server function", obj.Name())
		case markedPackage(pass, obj.Pkg()):
			pass.Reportf(id.Pos(), "%s.%s is a host's client, which is server code: use it in a UseServer body or a server function",
				obj.Pkg().Name(), obj.Name())
		case pass.ImportObjectFact(obj, &so):
			pass.Reportf(id.Pos(), "%s.%s is server code, which a browser can't run (%s): use it in a UseServer body or a server function",
				obj.Pkg().Name(), obj.Name(), so.String())
		default:
			var fact serverPackage
			if reported[path] || !pass.ImportPackageFact(obj.Pkg(), &fact) {
				return true
			}

			reported[path] = true

			chain := append([]string{pass.Pkg.Path()}, fact.Chain...)
			pass.Reportf(id.Pos(), "%s.%s is server code, which a browser can't run (%s): use it in a UseServer body or a server function",
				obj.Pkg().Name(), obj.Name(), strings.Join(chain, " imports "))
		}

		return true
	})
}

// pedanticFile asks every function to say where it runs, and keeps
// use-client functions off server code.
func pedanticFile(pass *analysis.Pass, c *code, f *ast.File) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}

		if _, ok := DirectiveOf(pass.Fset, f, fd); !ok {
			pass.Reportf(fd.Name.Pos(), "say where %s runs: // prx:use-server or // prx:use-client first in its body", fd.Name.Name)

			continue
		}

		if !c.clients[fd] {
			continue
		}

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			// a UseServer body in it is server code
			if lit, ok := n.(*ast.FuncLit); ok && c.inSpan(lit.Pos()) {
				return false
			}

			stmt, ok := n.(*ast.ExprStmt)
			if !ok {
				return true
			}

			call, ok := ast.Unparen(stmt.X).(*ast.CallExpr)
			if !ok {
				return true
			}

			if fn := calleeOf(pass.TypesInfo, call); fn != nil && isServerFunc(pass, fn) {
				pass.Reportf(call.Pos(), "%s drops the future of server function %s: keep it, or await it", fd.Name.Name, fn.Name())
			}

			return true
		})
	}
}

func isServerFunc(pass *analysis.Pass, fn *types.Func) bool {
	var f serverFunction

	return pass.ImportObjectFact(fn, &f)
}
