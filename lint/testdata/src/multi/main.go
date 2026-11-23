// Package main is an extension split into packages.
package main

import (
	"multi/pages/a"
	"multi/server"

	"github.com/sideways-works/piperun/prx/plugin"
)

func main() { plugin.Init(a.Page, plugin.Provide[*server.Store](server.Open)) }
