// Package plugin is a plugin's entry: main calls Init with the app's root
// component and the plugin's options, and the same source serves describe,
// the server process the gateway keeps, and the browser's WebAssembly.
//
//	func main() {
//		plugin.Init(app,
//			plugin.Describe(description),
//			plugin.Locales(locales),
//			plugin.Provide[*sql.DB](openOrders),
//		)
//	}
//
//	func app(c *prx.Ctx) prx.Node {
//		return prx.Pages(prx.Page("orders", ordersRead, orders))
//	}
//
// describe reads the pages, their actions and the access each needs off
// app's root, and the reads off their declarations. Dependencies are
// provided by type, a pointer or an interface; a constructor names what it
// needs by its parameters, and Init checks the whole graph (a type nothing
// provides, one provided twice, a cycle) without building anything. Each
// is built on first use, once per process, and what closes is closed in
// reverse order when the process ends.
package plugin

import (
	"errors"
	"io/fs"

	"github.com/sideways-works/piperun/prx"
)

// Option is one of Init's options.
type Option func(c *config) error

type config struct {
	// providers are the server's alone; the browser's build has none
	providers []any
	locales   fs.FS
	describe  any
	calls     map[string]prx.CallHandler
}

// Locales are the extension's words: en.json, de.json, fr.json and
// he.json at its root.
func Locales(fsys fs.FS) Option {
	return Option(func(c *config) error {
		c.locales = fsys

		return nil
	})
}

// Describe is the rest of the plugin's describe answer (its name, kind,
// version, what it implements, its routes), a value that marshals to a
// JSON object; Init adds ui.
func Describe(base any) Option {
	return Option(func(c *config) error {
		c.describe = base

		return nil
	})
}

// Handle answers a call of the plugin's own, such as route or receive, as
// a handler of rounds: an answer of {"host": [...]} asks for host calls,
// and it runs again with their answers.
func Handle(call string, h prx.CallHandler) Option {
	return Option(func(c *config) error {
		if c.calls == nil {
			c.calls = map[string]prx.CallHandler{}
		}

		c.calls[call] = h

		return nil
	})
}

// Secrets are the secrets an admin approved for the plugin at install, by
// the names its manifest declares. Only server code reads them: the
// browser's build refuses them.
type Secrets interface {
	Secret(name string) (string, error)
}

// SecretsAt is where the sandbox puts the approved secrets, a file each.
const SecretsAt = "/piperun/secrets"

// SecretsEnv, when set, names the directory of the approved secrets in
// place of SecretsAt: a plugin running without a sandbox has no SecretsAt.
const SecretsEnv = "PIPERUN_SECRETS"

var errCall = errors.New("plugin")
