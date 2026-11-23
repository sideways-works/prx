// Package hooks holds an extension's custom hooks.
package hooks

import (
	"multi/server"

	"github.com/sideways-works/piperun/prx"
)

// UseRecords reads the records where the page runs.
func UseRecords(c *prx.Ctx) []server.Record {
	return server.ListRecords(c).Value()
}
