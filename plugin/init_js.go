//go:build js && wasm

package plugin

import "github.com/sideways-works/piperun/prx"

// Init, in the browser's worker, serves the app's pages there: options
// are the server's, and the build replaces them with stubs.
func Init(app prx.Component, _ ...Option) { prx.RunWorker(app) }

// Provide, in the browser's build, provides nothing: dependencies are the
// server's.
func Provide[T any](any) Option { return Option(func(*config) error { return nil }) }
