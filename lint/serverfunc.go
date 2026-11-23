package lint

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// The packages the rules know by their objects.
const (
	UIPath      = "github.com/sideways-works/piperun/prx"
	PluginPath  = UIPath + "/plugin"
	PiperunPath = UIPath + "/piperun"
)

// ServerFunc is a function whose body starts with `// piperun:use-server`.
type ServerFunc struct {
	Decl     *ast.FuncDecl
	File     *ast.File
	Func     *types.Func
	Name     string
	Requires string
	// Result is the T of its prx.Future[T]; Params are its arguments after
	// the context.
	Result types.Type
	Params []*types.Var
	// Recv is a method's receiver, nil for a function.
	Recv types.Type
}

// Problem is what a rule found, and where.
type Problem struct {
	Pos     token.Pos
	Message string
}

// ServerFuncs are a package's server functions and what is wrong with
// any of them.
func ServerFuncs(fset *token.FileSet, files []*ast.File, info *types.Info) ([]ServerFunc, []Problem) {
	var (
		out   []ServerFunc
		probs []Problem
	)

	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}

			dir, ok := DirectiveOf(fset, f, fd)
			if !ok {
				continue
			}

			if dir.Bad != "" {
				probs = append(probs, Problem{Pos: dir.Pos, Message: dir.Bad})

				continue
			}

			if dir.Kind != UseServer {
				continue
			}

			sf, why := serverFunc(f, fd, dir, info)
			probs = append(probs, why...)

			if len(why) == 0 {
				out = append(out, sf)
			}
		}
	}

	return out, probs
}

func serverFunc(f *ast.File, fd *ast.FuncDecl, dir Directive, info *types.Info) (ServerFunc, []Problem) {
	fn, _ := info.Defs[fd.Name].(*types.Func) //nolint:errcheck // nil for a declaration that didn't check
	if fn == nil {
		return ServerFunc{}, nil
	}

	sig, _ := fn.Type().(*types.Signature) //nolint:errcheck // a function's
	name := fd.Name.Name
	sf := ServerFunc{Decl: fd, File: f, Func: fn, Requires: dir.Requires}

	var probs []Problem

	bad := func(pos token.Pos, format string, args ...any) {
		probs = append(probs, Problem{Pos: pos, Message: fmt.Sprintf("server function %s: ", name) + fmt.Sprintf(format, args...)})
	}

	if sig.TypeParams().Len() > 0 {
		bad(fd.Name.Pos(), "a server function isn't generic")
	}

	recv := ""

	if r := sig.Recv(); r != nil {
		sf.Recv = r.Type()

		base := r.Type()
		if p, ok := base.(*types.Pointer); ok {
			base = p.Elem()
		}

		if n, ok := base.(*types.Named); ok {
			recv = n.Obj().Name()
		}

		if why := stateful(base); why != "" {
			bad(fd.Recv.Pos(), "its receiver %s holds server state (%s): make it a plain function", types.TypeString(r.Type(), relative(fn.Pkg())), why)
		}
	}

	sf.Name = Name(recv, name)

	if sig.Results().Len() != 1 || futureOf(sig.Results().At(0).Type()) == nil {
		bad(fd.Type.Pos(), "it returns prx.Future[T]")
	} else {
		sf.Result = futureOf(sig.Results().At(0).Type())
		if why := Encodable(sf.Result); why != "" {
			bad(fd.Type.Results.Pos(), "its result %s can't be encoded: %s", types.TypeString(sf.Result, relative(fn.Pkg())), why)
		}
	}

	params := sig.Params()
	if params.Len() == 0 || !isContext(params.At(0).Type()) {
		bad(fd.Type.Params.Pos(), "it takes a context.Context first")

		return sf, probs
	}

	for i := 1; i < params.Len(); i++ {
		v := params.At(i)
		sf.Params = append(sf.Params, v)

		if why := Encodable(v.Type()); why != "" {
			bad(v.Pos(), "argument %s of type %s can't be encoded: %s", nameOr(v.Name(), i), types.TypeString(v.Type(), relative(fn.Pkg())), why)
		}
	}

	return sf, probs
}

func nameOr(name string, i int) string {
	if name == "" || name == "_" {
		return strconv.Itoa(i)
	}

	return name
}

func relative(pkg *types.Package) types.Qualifier {
	return func(p *types.Package) string {
		if p == pkg {
			return ""
		}

		return p.Name()
	}
}

// futureOf is the T of prx.Future[T], nil for any other type.
func futureOf(t types.Type) types.Type {
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != UIPath || n.Obj().Name() != "Future" || n.TypeArgs().Len() != 1 {
		return nil
	}

	return n.TypeArgs().At(0)
}

func isContext(t types.Type) bool {
	n, ok := t.(*types.Named)

	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "context" && n.Obj().Name() == "Context"
}

// stateful says what state a receiver's type holds: the fields of a
// struct, the elements of a slice or a map, or a func's or chan's.
func stateful(t types.Type) string {
	switch u := t.Underlying().(type) {
	case *types.Struct:
		var names []string
		for f := range u.Fields() {
			names = append(names, f.Name())
		}

		if len(names) > 0 {
			return "fields " + strings.Join(names, ", ")
		}

		return ""
	case *types.Basic:
		return ""
	default:
		return "a " + kindOf(u)
	}
}

// Encodable says why values of t can't go between the browser and the
// server as JSON, "" when they can: funcs, chans and interface values
// can't, nor complex numbers or unsafe pointers.
func Encodable(t types.Type) string { return encodable(t, map[types.Type]bool{}) }

func encodable(t types.Type, seen map[types.Type]bool) string {
	if seen[t] || marshals(t) {
		return ""
	}

	seen[t] = true

	switch u := t.(type) {
	case *types.Named:
		return encodable(u.Underlying(), seen)
	case *types.Alias:
		return encodable(types.Unalias(u), seen)
	case *types.Basic:
		switch {
		case u.Kind() == types.UnsafePointer:
			return "an unsafe pointer"
		case u.Info()&types.IsComplex != 0:
			return "a complex number"
		}

		return ""
	case *types.Pointer:
		return encodable(u.Elem(), seen)
	case *types.Slice:
		return encodable(u.Elem(), seen)
	case *types.Array:
		return encodable(u.Elem(), seen)
	case *types.Map:
		if k, ok := u.Key().Underlying().(*types.Basic); !ok || k.Info()&(types.IsString|types.IsInteger) == 0 {
			if !marshals(u.Key()) {
				return "a map whose keys aren't strings or integers"
			}
		}

		return encodable(u.Elem(), seen)
	case *types.Struct:
		for f := range u.Fields() {
			if !f.Exported() || strings.HasPrefix(reflectTag(u, f), "-") {
				continue
			}

			if why := encodable(f.Type(), seen); why != "" {
				return "its field " + f.Name() + " is " + why
			}
		}

		return ""
	default:
		return "a " + kindOf(t)
	}
}

func kindOf(t types.Type) string {
	switch t.Underlying().(type) {
	case *types.Signature:
		return "func"
	case *types.Chan:
		return "chan"
	case *types.Interface:
		return "interface value"
	case *types.Slice, *types.Map, *types.Array:
		return "collection"
	case *types.Pointer:
		return "pointer"
	}

	return t.String()
}

// marshals says whether t, or its pointer, encodes itself.
func marshals(t types.Type) bool {
	for _, tt := range []types.Type{t, types.NewPointer(t)} {
		for sel := range types.NewMethodSet(tt).Methods() {
			if n := sel.Obj().Name(); n == "MarshalJSON" || n == "MarshalText" {
				return true
			}
		}
	}

	return false
}

func reflectTag(s *types.Struct, f *types.Var) string {
	for i := range s.NumFields() {
		if s.Field(i) == f {
			tag := s.Tag(i)
			if _, v, ok := strings.Cut(tag, `json:"`); ok {
				v, _, _ = strings.Cut(v, `"`)

				return v
			}
		}
	}

	return ""
}
