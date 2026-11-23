package lint

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// code is where a package's code runs: the extents of server code, and the
// declarations only server code reaches.
type code struct {
	spans [][2]token.Pos
	// server are the declarations only server code reaches: functions,
	// types with their methods, and variables.
	server map[ast.Node]bool
	// methods are each type's methods, by the type.
	methods map[ast.Node][]*ast.FuncDecl
	// clients are the functions marked use-client, servers those marked
	// use-server.
	clients map[*ast.FuncDecl]bool
	servers map[*ast.FuncDecl]bool
	// decls are the package-level declarations by their objects.
	decls map[types.Object]ast.Node
	// shaped are the functions a component or a hook is: they take a
	// *prx.Ctx or answer a prx.Node; open are the declarations another
	// package may use.
	shaped map[*ast.FuncDecl]bool
	open   map[ast.Node]bool
}

// regionsOf reads where a package's code runs. Server code is a UseServer
// body, a server function's body, a plugin.Provide option, and what only
// server code reaches: functions, types and their methods, variables. The
// rest may run in the browser.
func regionsOf(fset *token.FileSet, files []*ast.File, info *types.Info, pkg *types.Package) *code {
	c := &code{
		server: map[ast.Node]bool{}, methods: map[ast.Node][]*ast.FuncDecl{},
		clients: map[*ast.FuncDecl]bool{}, servers: map[*ast.FuncDecl]bool{},
		shaped: map[*ast.FuncDecl]bool{}, open: map[ast.Node]bool{},
	}

	decls := map[types.Object]ast.Node{}
	seeds := map[ast.Node]bool{}
	c.decls = decls

	for _, f := range files {
		c.declsOf(fset, f, info, decls)
	}

	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && len(fd.Recv.List) > 0 {
				if t := decls[recvType(info, fd)]; t != nil {
					c.methods[t] = append(c.methods[t], fd)
				}
			}
		}

		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			fn := calleeOf(info, call)

			switch {
			case is(fn, UIPath, "UseServer") && len(call.Args) >= 2:
				if lit, ok := ast.Unparen(call.Args[1]).(*ast.FuncLit); ok {
					c.spans = append(c.spans, [2]token.Pos{lit.Pos(), lit.End()})
				}
			case is(fn, PluginPath, "Provide") && len(call.Args) == 1:
				// the browser's build takes the whole option out, its type too
				c.spans = append(c.spans, [2]token.Pos{call.Pos(), call.End()})

				if d := decls[objOf(info, call.Args[0])]; d != nil {
					seeds[d] = true
				}
			}

			return true
		})
	}

	c.infer(info, pkg, decls, seeds)

	return c
}

// declsOf keeps a file's package-level declarations by their objects, and
// its functions' directives.
func (c *code) declsOf(fset *token.FileSet, f *ast.File, info *types.Info, decls map[types.Object]ast.Node) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			c.funcOf(fset, f, d, info, decls)
		case *ast.GenDecl:
			specsOf(d, info, decls)
		}
	}
}

// funcOf keeps a function by its object, and what its directive says.
func (c *code) funcOf(fset *token.FileSet, f *ast.File, d *ast.FuncDecl, info *types.Info, decls map[types.Object]ast.Node) {
	obj := info.Defs[d.Name]
	if obj != nil && d.Recv == nil {
		decls[obj] = d
	}

	if fn, ok := obj.(*types.Func); ok && clientShaped(fn) {
		c.shaped[d] = true
	}

	dir, ok := DirectiveOf(fset, f, d)
	if !ok || dir.Bad != "" {
		return
	}

	switch dir.Kind {
	case UseServer:
		c.servers[d] = true
		c.spans = append(c.spans, [2]token.Pos{d.Body.Pos(), d.Body.End()})
	case UseClient:
		c.clients[d] = true
	}
}

// specsOf keeps a declaration's types and variables by their objects.
func specsOf(d *ast.GenDecl, info *types.Info, decls map[types.Object]ast.Node) {
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if obj := info.Defs[s.Name]; obj != nil {
				decls[obj] = s
			}
		case *ast.ValueSpec:
			for _, n := range s.Names {
				if obj := info.Defs[n]; obj != nil && n.Name != "_" {
					decls[obj] = s
				}
			}
		}
	}
}

// recvType is the type a method is declared on.
func recvType(info *types.Info, fd *ast.FuncDecl) types.Object {
	t := info.TypeOf(fd.Recv.List[0].Type)
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}

	if n, ok := t.(*types.Named); ok {
		return n.Obj()
	}

	return nil
}

// infer finds the declarations only server code reaches: those no code
// that may run in the browser refers to, until nothing changes. A method's
// receiver names its type without reaching it.
func (c *code) infer(info *types.Info, pkg *types.Package, decls map[types.Object]ast.Node, seeds map[ast.Node]bool) {
	refs := c.refsOf(info, decls)

	// what another package may use, a component or a hook aside, counts as
	// server code here: that package says where it uses it, by its fact
	for obj, d := range decls {
		c.open[d] = c.open[d] || pkg.Name() != mainName && obj.Exported()
	}

	for _, d := range decls {
		if c.candidate(d) && (seeds[d] || len(refs[d]) > 0 || c.open[d]) {
			c.server[d] = true
		}
	}

	for changed := true; changed; {
		changed = false

		for d := range c.server {
			if seeds[d] {
				continue
			}

			for _, at := range refs[d] {
				if !c.inServer(at) {
					delete(c.server, d)

					changed = true

					break
				}
			}
		}
	}
}

// refsOf are where the package refers to each declaration, its methods'
// receivers aside.
func (c *code) refsOf(info *types.Info, decls map[types.Object]ast.Node) map[ast.Node][]token.Pos {
	recv := map[*ast.Ident]bool{}

	for _, fds := range c.methods {
		for _, fd := range fds {
			ast.Inspect(fd.Recv, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					recv[id] = true
				}

				return true
			})
		}
	}

	refs := map[ast.Node][]token.Pos{}

	for id, obj := range info.Uses {
		if d := decls[obj]; d != nil && !recv[id] {
			refs[d] = append(refs[d], id.Pos())
		}
	}

	return refs
}

// candidate says whether a declaration may be server code alone: one no
// directive marks, and no component or hook another package may use.
func (c *code) candidate(d ast.Node) bool {
	fd, ok := d.(*ast.FuncDecl)
	if !ok {
		return true
	}

	if c.clients[fd] || c.servers[fd] || fd.Name.Name == mainName || fd.Name.Name == "init" {
		return false
	}

	return !c.clientMethod(d, fd)
}

// mainName is a command's package and its function.
const mainName = "main"

// clientMethod says whether a method of type d is a component or a hook
// another package may use: client code, whatever its type is.
func (c *code) clientMethod(d ast.Node, fd *ast.FuncDecl) bool {
	return c.open[d] && c.shaped[fd]
}

// clientShaped says whether fn is a component or a hook: it takes a
// *prx.Ctx, or answers a prx.Node or a prx.Component.
func clientShaped(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}

	for _, t := range []*types.Tuple{sig.Params(), sig.Results()} {
		for v := range t.Variables() {
			if uiType(v.Type(), "Ctx", "Node", "Component") {
				return true
			}
		}
	}

	return false
}

// uiType says whether t is one of prx's named types, through pointers
// and slices.
func uiType(t types.Type, names ...string) bool {
	for {
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()

			continue
		case *types.Slice:
			t = u.Elem()

			continue
		case *types.Alias:
			t = types.Unalias(u)

			continue
		case *types.Named:
			return u.Obj().Pkg() != nil && u.Obj().Pkg().Path() == UIPath && slices.Contains(names, u.Obj().Name())
		}

		return false
	}
}

// inSpan says whether pos is in a UseServer body, a server function's or
// a plugin.Provide option.
func (c *code) inSpan(pos token.Pos) bool {
	for _, s := range c.spans {
		if s[0] <= pos && pos < s[1] {
			return true
		}
	}

	return false
}

// inServer says whether pos is in server code.
func (c *code) inServer(pos token.Pos) bool {
	if c.inSpan(pos) {
		return true
	}

	for d := range c.server {
		if d.Pos() <= pos && pos < d.End() {
			return true
		}

		for _, m := range c.methods[d] {
			if m.Pos() <= pos && pos < m.End() && !c.clientMethod(d, m) {
				return true
			}
		}
	}

	return false
}

// calleeOf is the function a call calls, through a generic instance too.
func calleeOf(info *types.Info, call *ast.CallExpr) *types.Func {
	fn, _ := objOf(info, call.Fun).(*types.Func) //nolint:errcheck // nil for anything else

	return fn
}

// objOf is the object an expression names.
func objOf(info *types.Info, e ast.Expr) types.Object {
	switch f := ast.Unparen(e).(type) {
	case *ast.IndexExpr:
		return objOf(info, f.X)
	case *ast.IndexListExpr:
		return objOf(info, f.X)
	case *ast.Ident:
		return info.Uses[f]
	case *ast.SelectorExpr:
		return info.Uses[f.Sel]
	}

	return nil
}

// is says whether fn is the package path's function name.
func is(fn *types.Func, path, name string) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == path && fn.Name() == name
}
