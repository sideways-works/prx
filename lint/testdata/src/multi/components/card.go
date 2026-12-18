// Package components holds components two pages share.
package components

import (
	"multi/server"

	"github.com/sideways-works/prx"
	"hostclient"
)

// Card shows a record.
func Card(r server.Record) prx.Node { return prx.Text(server.Shout(r.Name)) }

// Leaky is a component: what it uses is reported here, where it is.
func Leaky(c *prx.Ctx) prx.Node {
	_ = hostclient.From(c) // want `hostclient.From is a host's client, which is server code: use it in a UseServer body or a server function`

	return prx.Text("x")
}
