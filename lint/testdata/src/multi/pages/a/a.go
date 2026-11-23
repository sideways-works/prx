// Package a is a page.
package a

import (
	"context"

	"multi/components"
	"multi/hooks"
	"multi/server"
	"multi/wrap"

	"github.com/sideways-works/piperun/prx"
)

// Page shows the records.
func Page(c *prx.Ctx) prx.Node {
	recs := hooks.UseRecords(c)

	prx.UseServer(c, func(ctx context.Context) {
		_ = server.Repos(ctx)
		_ = prx.UseDependency[*server.Store](ctx)
		_ = wrap.Repos(ctx)
	})

	_ = server.Repos(c) // want `server.Repos is server code, which a browser can't run \(server.Repos uses server.repos uses piperun.From\): use it in a UseServer body or a server function`
	_ = wrap.Repos(c)   // want `wrap.Repos is server code, which a browser can't run \(multi/pages/a imports multi/wrap imports multi/server \(server.Repos uses server.repos uses piperun.From\)\): use it in a UseServer body or a server function`

	return components.Card(recs[0])
}
