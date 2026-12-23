// Package plugin is a plugin's entry: main calls Init with the app's root
// component and the plugin's options, and the same source serves describe,
// the server process the host keeps, and the browser's WebAssembly.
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
	"fmt"
	"io/fs"
	"slices"

	"github.com/sideways-works/prx"
)

// Option is one of Init's options.
type Option func(c *config) error

type config struct {
	// providers are the server's alone; the browser's build has none
	providers []any
	locales   fs.FS
	describe  any
	module    string
	bundle    *prx.BundleInfo
	elements  []prx.ElementInfo
	mounts    []prx.MountInfo
	calls     map[string]prx.CallHandler
	tools     []tool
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

// Module names the script that defines the plugin's own elements
// ([prx.Embed]): a path inside the plugin's release, such as
// web/graph.js, that its manifest ships (files, include or assets).
// describe says it as ui.module; the host serves the file from the release
// it pinned. A path outside the release, or no script, is refused.
func Module(path string) Option {
	return Option(func(c *config) error {
		if err := prx.CheckModulePath(path); err != nil {
			return fmt.Errorf("plugin: %w", err)
		}

		c.module = path

		return nil
	})
}

// Bundle names the plugin's own UI bundle: entry, the script of the
// bundle that defines its elements, and the languages it ships words in,
// each a locales/<lang>.json beside the entry. describe says them as
// ui.bundle; the manifest's ui.bundle lists the bundle's files with their
// digests, and a host refuses a plugin whose two disagree.
func Bundle(entry string, languages ...string) Option {
	return Option(func(c *config) error {
		b := prx.BundleInfo{Entry: entry, Languages: slices.Sorted(slices.Values(languages))}
		if err := b.Check(); err != nil {
			return fmt.Errorf("plugin: %w", err)
		}

		c.bundle = &b

		return nil
	})
}

// Elements declares the plugin's own elements, which its bundle's entry
// defines and its pages draw with [prx.Element]: each tag, in the
// plugin's namespace, with the props it takes, the events it sends, and
// the host's points it mounts at with the access it needs there.
// describe lists them as ui.elements and their mounts in ui.mounts; a
// host draws no other, and sets no other prop.
func Elements(defs ...prx.ElementDef) Option {
	return Option(func(c *config) error {
		for _, d := range defs {
			info := d.Info()
			if err := info.Check(""); err != nil {
				return fmt.Errorf("plugin: %w", err)
			}

			mounts := d.MountInfos()
			for _, m := range mounts {
				if err := info.CheckMount(m); err != nil {
					return fmt.Errorf("plugin: %w", err)
				}
			}

			c.elements = append(c.elements, info)
			c.mounts = append(c.mounts, mounts...)
		}

		return nil
	})
}

// Handle answers a call of the plugin's own, such as route or receive, as
// a handler of rounds: an answer of {"host": [...]} asks for host calls,
// and it runs again with their answers, those of every round so far.
// The operation call is the tools' ([Tool]), and Handle refuses it.
func Handle(call string, h prx.CallHandler) Option {
	return Option(func(c *config) error {
		if call == prx.CallOperation {
			return fmt.Errorf("plugin: %w: the %s call answers the plugin's tools, each added with plugin.Tool", prx.ErrTool, call)
		}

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

// SecretsAt is where a host's sandbox puts the approved secrets, a file
// each, unless it names another directory in SecretsEnv.
const SecretsAt = "/run/prx/secrets" //nolint:gosec // a directory, not a credential

// SecretsEnv, when set, names the directory of the approved secrets in
// place of SecretsAt: a host sets it for a plugin it runs without a
// sandbox, or that it mounts the secrets elsewhere for.
const SecretsEnv = "PRX_SECRETS"

var errCall = errors.New("plugin")
