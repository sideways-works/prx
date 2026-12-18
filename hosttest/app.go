// Package hosttest is the conformance kit for a host of prx plugins: a
// reference plugin ([App]) and the checks ([Run]) a host runs against
// itself, in its own tests, to prove it hosts plugins as prx expects.
//
// The host installs the reference plugin as it installs any other, its
// program being [Main] (often the test binary itself), grants [Read] to
// both of the kit's viewers and [Write] to [Writer] alone, and answers
// [Host]: it opens the plugin's pages and sends their events as a
// browser would, and mounts its elements at its points, through the
// host's own API. The kit names no roles: the
// host grants the accesses as it grants any plugin's, in its own words.
//
//	func TestHostsPrxPlugins(t *testing.T) {
//		hosttest.Run(t, myHost{...})
//	}
package hosttest

import (
	"context"
	"embed"
	"io/fs"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// The reference plugin's name, version and kind, as describe says them.
const (
	Name    = "prx-conformance"
	Version = "0.1.0"
	Kind    = "extension"
)

// The accesses the reference plugin declares: Read opens its pages,
// Write changes the counter on the server.
const (
	Read  = "conformance:read"
	Write = "conformance:write"
)

// The reference plugin's pages.
const (
	// PageCounter is a count, its buttons and a refusal.
	PageCounter = "counter"
	// PageElements holds every element of [prx.Types].
	PageElements = "elements"
	// PageWriters is a page only a holder of Write opens.
	PageWriters = "writers"
	// PageRecord shows the prop it takes, [PropItem].
	PageRecord = "record"
)

// The props the checks pass: PageRecord takes PropItem; no page takes
// PropOther, which the host drops.
const (
	PropItem  = "item"
	PropOther = "other"
)

// The counter page's keys, the end of each element's full key.
const (
	KeyCount  = "count"
	KeyAdd    = "add"
	KeyBump   = "bump"
	KeyRefuse = "refuse"
	// KeyItem is the record page's text of its item.
	KeyItem = "item"
)

// CellCount is the counter page's cell of the count.
const CellCount = "root.0"

// ElementTag is the reference plugin's own element, which its bundle's
// entry defines; it takes ElementProps.
const ElementTag = "prx-conformance-card"

// ElementProps are the props the element takes.
var ElementProps = []string{"title", "count"} //nolint:gochecknoglobals // a list to read

// PanelTag is the reference plugin's element that the host mounts itself,
// at PointPanel: it takes PropItem and needs Write, so a [Writer] sees it
// and a [Reader] doesn't.
const PanelTag = "prx-conformance-panel"

// PointPanel is the point the panel mounts at, a panel of the host's
// records whose point knows PropItem.
const PointPanel = "record.panel"

//go:embed locales/*.json
var locales embed.FS

// ModulePath is the reference plugin's module, defining its embedded
// element, as describe names it: a file of [Release].
const ModulePath = "web/prx-conformance.js"

//go:embed release
var release embed.FS

// Release are the files the reference plugin's release holds beside its
// program and manifest: its module, its UI's bundle, and scripts neither
// describe nor the manifest names.
// The host installs them with the program, as any plugin's release.
func Release() fs.FS {
	sub, err := fs.Sub(release, "release")
	if err != nil {
		panic(err)
	}

	return sub
}

// App is the reference plugin's root.
func App(*prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Pages(
		prx.Page(PageCounter, Read, counter).Mount("nav", "", "Counter", nil),
		prx.Page(PageElements, Read, elements),
		prx.Page(PageWriters, Write, writers),
		prx.Page(PageRecord, Read, record).Takes(PropItem).Mount("record.tab", "", "Record", nil),
	)
}

// Options are the reference plugin's options to plugin.Init.
func Options() []plugin.Option {
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}

	return []plugin.Option{
		plugin.Locales(sub),
		plugin.Describe(map[string]any{"name": Name, "kind": Kind, "version": Version}),
		plugin.Module(ModulePath),
		plugin.Bundle(BundleEntry, BundleLanguages...),
		plugin.Elements(
			prx.DefineElement(ElementTag, ElementProps...).Sends("change"),
			prx.DefineElement(PanelTag, PropItem).Needs(Write).Mount(PointPanel, "", "Panel", map[string]string{"de": "Tafel"}),
		),
	}
}

// Main runs the reference plugin as its program: describe, ui and serve
// <socket>, as any plugin built on prx.
func Main() { plugin.Init(App, Options()...) }

// counter is a count that a holder of Write adds to on the server, that
// anyone bumps where the page runs, and a button whose event the plugin
// refuses.
func counter(c *prx.Ctx) prx.Node {
	// prx:use-client
	count := prx.UseState(c, 0)

	add := prx.UseServer(c, func(context.Context) error {
		count.Set(count.Get() + 1)

		return nil
	}, prx.Requires(Write))

	return prx.Stack(
		prx.Heading(prx.T("title")),
		prx.Text(count).Keyed(KeyCount),
		prx.Button(prx.T("add"), prx.OnClick(add)).Keyed(KeyAdd),
		prx.Button(prx.T("bump"), prx.OnClick(func() { count.Set(count.Get() + 1) })).Keyed(KeyBump),
		prx.Button(prx.T("refuse"), prx.OnClick(func() error { return prx.Refuse(prx.T("refused")) })).Keyed(KeyRefuse),
	)
}

// writers is a page for a holder of Write alone.
func writers(*prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Heading(prx.T("writers"))
}

// record shows the item its mount names.
func record(c *prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Text(prx.Plain(c.Prop(PropItem))).Keyed(KeyItem)
}
