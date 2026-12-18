// Command prx-editor is an example plugin, the template for a
// repository-type plugin with its own UI: a CodeMirror 6 editor of one
// file, built as a bundle (an entry, chunks and a worker) that runs framed
// through the bridge. The host mounts its element at the file view's
// editor point, and its page draws the same element beside the file's
// path. See README.md.
package main

import (
	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// The plugin's accesses, as its manifest declares them: Read opens a file
// in the editor; a viewer without Write gets it read only.
const (
	Read  = "editor:read"
	Write = "editor:write"
)

// Tag is the plugin's own element, which its bundle's entry defines.
const Tag = "prx-editor-file"

// Point is where the host mounts the element: the editor of a file's
// view, whose point knows the repository and the file's path.
const Point = "file.editor"

// Entry is the bundle's entry, which npm run build writes.
const Entry = "ui/main.js"

// languages are the languages the bundle ships words in, each a
// ui/locales/<lang>.json that npm run build writes from src/locales.
var languages = []string{"de", "en", "fr", "he"}

// The element's props: the point passes repo and path; the host sets
// readOnly (a viewer without Write) and fontSize (the viewer's own
// setting) itself.
var props = []string{"repo", "path", "readOnly", "fontSize"}

func main() { plugin.Init(app, options()...) }

func options() []plugin.Option {
	return []plugin.Option{
		plugin.Describe(map[string]any{"name": "prx-editor", "kind": "extension", "version": "0.1.0"}),
		plugin.Bundle(Entry, languages...),
		plugin.Elements(
			prx.DefineElement(Tag, props...).
				Sends("dirty").
				Needs(Read).
				Mount(Point, "", "Edit", map[string]string{"de": "Bearbeiten", "fr": "Modifier", "he": "עריכה"}),
		),
	}
}

func app(*prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Pages(prx.Page("file", Read, file).Takes("repo", "path"))
}

// file is a page of the plugin's own that holds the editor below the
// file's path: the page owns the layout, the element the editor and all
// it holds. The element tells the host itself whether it holds changes,
// so the page sends its events nowhere.
func file(c *prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Stack(
		prx.Heading(prx.Plain(c.Prop("path"))),
		prx.Element(Tag, prx.Plain(c.Prop("path")), map[string]prx.Value{
			"repo": prx.Plain(c.Prop("repo")),
			"path": prx.Plain(c.Prop("path")),
		}),
	)
}
