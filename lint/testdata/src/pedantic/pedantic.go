// Package pedantic says where each of its functions runs, or doesn't.
package pedantic

import (
	"context"
	"strings"

	"github.com/sideways-works/piperun/prx"
)

// count is a server function.
func count(ctx context.Context, q string) prx.Future[int] { // want count:"server function"
	// piperun:use-server
	return prx.Resolve(len(q))
}

// page runs wherever the page does.
func page(c *prx.Ctx) prx.Node {
	// piperun:use-client
	n := count(c, "q")

	save := prx.UseServer(c, func(ctx context.Context) error {
		count(ctx, "kept") // a UseServer body is server code

		return nil
	})

	_ = save

	return prx.Text(strings.Repeat("x", n.Value()))
}

// dropped calls a server function and drops what it answers.
func dropped(c *prx.Ctx) {
	// piperun:use-client
	count(c, "lost") // want `dropped drops the future of server function count: keep it, or await it`
}

// helper says nothing about where it runs.
func helper() string { return "x" } // want `say where helper runs: // piperun:use-server or // piperun:use-client first in its body`

// leaks is use-client, yet uses server code.
func leaks(ctx context.Context) {
	// piperun:use-client
	_ = prx.UseDependency[string](ctx) // want `prx.UseDependency is server code: use it in a UseServer body or a server function`
}

var _ = helper
