// Package quiet says nothing about where its functions run, and needs not.
package quiet

import "github.com/sideways-works/piperun/prx"

func page(c *prx.Ctx) prx.Node { return prx.Text(title()) }

func title() string { return "quiet" }

var _ = page
