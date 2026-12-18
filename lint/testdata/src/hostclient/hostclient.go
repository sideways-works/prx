// Package hostclient is a stand-in for a host's client.
package hostclient

//prx:server-only

import "context"

type Client struct{ Access Access }

type Access struct{}

func (Access) Repos(context.Context) ([]string, error) { return nil, nil }

func From(context.Context) *Client { return &Client{} }
