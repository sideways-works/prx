// Package wrap isn't a UI package, and uses server code of one. // want package:"multi/wrap imports multi/server \\(server.Repos uses server.repos uses hostclient.From\\)"
package wrap

import (
	"context"

	"multi/server"
)

// Repos asks the server package.
func Repos(ctx context.Context) []string { return server.Repos(ctx) }
