// Package lint holds the analyzers that keep an extension's UI code where
// it can run: server code in the plugin's process, the rest wherever a
// page runs, the browser's worker included. The same rules run as a
// golangci-lint module plugin, as a vettool, in the plugin build and in
// `piperun plugin build`.
//
// The default rules:
//   - a server function (a function whose body starts with
//     `// piperun:use-server`) takes a context.Context first and returns
//     prx.Future[T]; its arguments and T are encodable as JSON (no func,
//     chan or interface value); it is no method of a receiver that holds
//     state;
//   - prx.UseDependency, piperun's client and the plugin's secrets are used
//     in server code alone: a UseServer body, a server function, a
//     plugin.Provide constructor and what only those call;
//   - code that may run in the browser uses nothing of a server-only
//     package (a database, the network, other programs), named with the
//     chain of imports that brings it;
//   - an extension may span packages: an exported declaration of a UI
//     package that is no component or hook (it takes no *prx.Ctx and
//     answers no prx.Node) and that only server code there uses may use
//     server code, and the packages that import it report where their
//     client code uses it, with what it uses. A package that doesn't
//     import prx is server code as a whole once it uses server code.
//
// Pedantic, every function of a UI package (one that imports prx)
// says where it runs, with `// piperun:use-server` or
// `// piperun:use-client` first in its body; a use-client function that
// uses server code, or calls a server function and drops its future,
// fails.
package lint

import (
	"go/ast"
	"go/token"
	"strings"
)

// The directives a function's body starts with.
const (
	UseServer = "use-server"
	UseClient = "use-client"
	prefix    = "// piperun:"
)

// Directive is what a function's body starts with: where it runs, and the
// access a server function requires.
type Directive struct {
	Kind     string
	Requires string
	Pos      token.Pos
	// Bad says why the directive's words aren't one.
	Bad string
}

// DirectiveOf is the directive fn's body starts with, if it has one: the
// first comment on a line of its own before its first statement. A
// comment after the opening brace, on its line, doesn't count.
func DirectiveOf(fset *token.FileSet, f *ast.File, fn *ast.FuncDecl) (Directive, bool) {
	if fn.Body == nil {
		return Directive{}, false
	}

	end := fn.Body.Rbrace
	if len(fn.Body.List) > 0 {
		end = fn.Body.List[0].Pos()
	}

	brace := fset.Position(fn.Body.Lbrace).Line

	for _, cg := range f.Comments {
		if cg.End() <= fn.Body.Lbrace || cg.Pos() >= end {
			continue
		}

		for _, c := range cg.List {
			if c.Pos() <= fn.Body.Lbrace || c.Pos() >= end || fset.Position(c.Pos()).Line == brace {
				continue
			}

			if !strings.HasPrefix(c.Text, prefix) {
				return Directive{}, false
			}

			return parse(c), true
		}
	}

	return Directive{}, false
}

func parse(c *ast.Comment) Directive {
	words := strings.Fields(strings.TrimPrefix(c.Text, prefix))
	d := Directive{Pos: c.Pos()}

	if len(words) == 0 {
		d.Bad = "a directive names use-server or use-client"

		return d
	}

	d.Kind = words[0]

	switch {
	case d.Kind != UseServer && d.Kind != UseClient:
		d.Bad = "a directive is use-server or use-client, not " + d.Kind
	case len(words) == 1:
	case d.Kind == UseServer && len(words) == 2 && strings.HasPrefix(words[1], "requires=") && len(words[1]) > len("requires="):
		d.Requires = strings.TrimPrefix(words[1], "requires=")
	default:
		d.Bad = "use-server takes requires=<access> alone, use-client nothing"
	}

	return d
}

// Name is a server function's name on the wire: its name in lower case,
// its words split by -, a method's after its type's.
func Name(recv, fn string) string {
	if recv != "" {
		return kebab(recv) + "-" + kebab(fn)
	}

	return kebab(fn)
}

func kebab(s string) string {
	var b strings.Builder

	rs := []rune(s)
	for i, r := range rs {
		lower := r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		if !lower && r == '_' {
			if b.Len() > 0 {
				b.WriteByte('-')
			}

			continue
		}

		if r >= 'A' && r <= 'Z' {
			// a word starts at a capital after a small letter, or before one
			next := i+1 < len(rs) && rs[i+1] >= 'a' && rs[i+1] <= 'z'
			prev := i > 0 && (rs[i-1] >= 'a' && rs[i-1] <= 'z' || rs[i-1] >= '0' && rs[i-1] <= '9')

			if b.Len() > 0 && (prev || next && i > 0 && rs[i-1] >= 'A' && rs[i-1] <= 'Z') {
				b.WriteByte('-')
			}

			r += 'a' - 'A'
		}

		b.WriteRune(r)
	}

	return strings.TrimPrefix(b.String(), "-")
}
