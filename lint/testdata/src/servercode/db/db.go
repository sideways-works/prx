// Package db reaches the network.
package db

import "net/http"

// Fetch reads a page.
func Fetch(url string) (*http.Response, error) { return http.Get(url) }

// Name is what the package calls itself.
func Name() string { return "db" }
