// Package piperun is a stand-in for piperun's client.
package piperun

import "context"

type Client struct{ Access Access }

type Access struct{}

func (Access) Repos(context.Context) ([]string, error) { return nil, nil }

func From(context.Context) *Client { return &Client{} }
