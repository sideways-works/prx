package lint

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// An extension split into packages exports server code too: a server/
// package's helpers, its plugin.Provide constructors, the types its
// dependencies are. Its own pass can't see who uses them, so each exported
// declaration only server code reaches here that uses server code is
// marked with what it uses, and the packages that import it report where
// their client code uses it.

// markObjects marks the package's exported server code that uses server
// code, a type's exported methods too.
func markObjects(pass *analysis.Pass, c *code) {
	if pass.Pkg.Name() == mainName {
		return
	}

	m := &marker{pass: pass, c: c, methods: map[types.Object]*ast.FuncDecl{}, chains: map[ast.Node][]string{}, busy: map[ast.Node]bool{}}

	for d, fds := range c.methods {
		for _, fd := range fds {
			if obj := pass.TypesInfo.Defs[fd.Name]; obj != nil && !c.clientMethod(d, fd) {
				m.methods[obj] = fd
			}
		}
	}

	for obj, d := range c.decls {
		if !obj.Exported() || !c.server[d] {
			continue
		}

		if chain := m.chain(d, obj.Name()); chain != nil {
			pass.ExportObjectFact(obj, &serverObject{Chain: chain})
		}

		if _, ok := d.(*ast.TypeSpec); !ok {
			continue
		}

		for _, fd := range c.methods[d] {
			if obj := pass.TypesInfo.Defs[fd.Name]; obj != nil && obj.Exported() && !c.clientMethod(d, fd) {
				if chain := m.chain(fd, obj.Name()); chain != nil {
					pass.ExportObjectFact(obj, &serverObject{Chain: chain})
				}
			}
		}
	}
}

// marker finds what server code each declaration uses.
type marker struct {
	pass    *analysis.Pass
	c       *code
	methods map[types.Object]*ast.FuncDecl
	chains  map[ast.Node][]string
	busy    map[ast.Node]bool
}

// chain is what server code a declaration uses, outside UseServer bodies
// and plugin.Provide options, named from the declaration on; nil for none.
// A type's methods count as its own; a server function's call is fine.
func (m *marker) chain(d ast.Node, name string) []string {
	if ch, ok := m.chains[d]; ok || m.busy[d] {
		return ch
	}

	m.busy[d] = true
	defer delete(m.busy, d)

	nodes := []ast.Node{d}
	if _, ok := d.(*ast.TypeSpec); ok {
		for _, fd := range m.c.methods[d] {
			if !m.c.clientMethod(d, fd) {
				nodes = append(nodes, fd)
			}
		}
	}

	var found []string

	for _, n := range nodes {
		ast.Inspect(n, func(n ast.Node) bool {
			if found != nil {
				return false
			}

			if id, ok := n.(*ast.Ident); ok && !m.c.inSpan(id.Pos()) {
				found = m.uses(id)
			}

			return true
		})
	}

	var out []string
	if found != nil {
		out = append([]string{m.pass.Pkg.Name() + "." + name}, found...)
	}

	m.chains[d] = out

	return out
}

// uses is the server code an identifier names, nil for none.
func (m *marker) uses(id *ast.Ident) []string {
	obj := origin(m.pass.TypesInfo.Uses[id])
	if obj == nil || obj.Pkg() == nil {
		return nil
	}

	if obj.Pkg() == m.pass.Pkg {
		if fd := m.methods[obj]; fd != nil {
			return m.chain(fd, obj.Name())
		}

		d := m.c.decls[obj]
		if fd, ok := d.(*ast.FuncDecl); d == nil || ok && m.c.servers[fd] {
			return nil
		}

		return m.chain(d, obj.Name())
	}

	qual := obj.Pkg().Name() + "." + obj.Name()

	var (
		so serverObject
		sp serverPackage
	)

	switch path := obj.Pkg().Path(); {
	case path == UIPath && obj.Name() == "UseDependency",
		path == PluginPath && (obj.Name() == "Secrets" || obj.Name() == "Secret"),
		markedPackage(m.pass, obj.Pkg()):
		return []string{qual}
	case m.pass.ImportObjectFact(obj, &so):
		return so.Chain
	case m.pass.ImportPackageFact(obj.Pkg(), &sp):
		return []string{qual + " (" + sp.String() + ")"}
	}

	return nil
}

// origin is the generic object an instance's is, or the object.
func origin(obj types.Object) types.Object {
	switch o := obj.(type) {
	case *types.Func:
		return o.Origin()
	case *types.Var:
		return o.Origin()
	}

	return obj
}
