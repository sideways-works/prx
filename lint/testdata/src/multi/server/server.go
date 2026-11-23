// Package server holds an extension's server functions and the server
// code they use.
package server

import (
	"context"

	"github.com/sideways-works/piperun/prx"
	"github.com/sideways-works/piperun/prx/piperun"
	"github.com/sideways-works/piperun/prx/plugin"
)

// Record is what the pages show.
type Record struct{ Name string }

// Store is what the server code depends on.
type Store struct{ c *piperun.Client } // want Store:"server.Store uses piperun.Client"

// Open is a plugin.Provide constructor: the secrets are its own.
func Open(ctx context.Context, s plugin.Secrets) (*Store, error) { // want Open:"server.Open uses plugin.Secrets"
	_, err := s.Secret("DSN")

	return &Store{c: piperun.From(ctx)}, err
}

// Repos only server code may call.
func Repos(ctx context.Context) []string { // want Repos:"server.Repos uses server.repos uses piperun.From"
	return repos(ctx)
}

func repos(ctx context.Context) []string {
	seen, _ := piperun.From(ctx).Access.Repos(ctx)

	return seen
}

// Shout runs anywhere.
func Shout(s string) string { return s + "!" }

// ListRecords is a server function: any code may call it.
func ListRecords(ctx context.Context) prx.Future[[]Record] { // want ListRecords:"server function"
	// piperun:use-server
	var out []Record
	for _, r := range Repos(ctx) {
		out = append(out, Record{Name: Shout(r)})
	}

	return prx.Resolve(out)
}
