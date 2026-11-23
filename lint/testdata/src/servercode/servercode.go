// Package servercode uses server code where it may and where it may not.
package servercode

import (
	"context"
	"strings"

	"servercode/db"

	"github.com/sideways-works/piperun/prx"
	"github.com/sideways-works/piperun/prx/piperun"
	"github.com/sideways-works/piperun/prx/plugin"
)

type store struct{}

func main() {
	plugin.Init(page, plugin.Provide[*store](openStore))
}

// openStore is a constructor: server code, the secrets its own.
func openStore(ctx context.Context, s plugin.Secrets) (*store, error) {
	_, err := s.Secret("DSN")
	_, _ = db.Fetch(dsnHost())

	return &store{}, err
}

// dsnHost only a constructor calls: server code too.
func dsnHost() string { return strings.ToLower("DB") }

// repos is a server function: the client is its own.
func repos(ctx context.Context) prx.Future[[]string] { // want repos:"server function"
	// piperun:use-server
	seen, _ := piperun.From(ctx).Access.Repos(ctx)

	return prx.Resolve(seen)
}

func page(c *prx.Ctx) prx.Node {
	prx.UseServer(c, func(ctx context.Context) {
		_ = prx.UseDependency[*store](ctx)
		_, _ = piperun.From(ctx).Access.Repos(ctx)
		_, _ = db.Fetch("https://example.com")
	})

	_ = prx.UseDependency[*store](c) // want `prx.UseDependency is server code: use it in a UseServer body or a server function`
	_ = piperun.From(c)              // want `piperun's client \(piperun.From\) is server code: use it in a UseServer body or a server function`
	_ = db.Name()                    // want `db.Name is server code, which a browser can't run \(servercode imports servercode/db imports net/http\): use it in a UseServer body or a server function`

	return prx.Text(label(c))
}

// label runs where the page does, and leaks the secrets' name.
func label(c *prx.Ctx) string {
	var s plugin.Secrets // want `the plugin's secrets \(Secrets\) are server code: read them in a plugin.Provide constructor or a server function`

	_ = s

	return repos(c).Value()[0]
}
