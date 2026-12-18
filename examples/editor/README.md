# prx-editor: a file editor as a plugin's own UI

A small plugin whose UI is a CodeMirror 6 editor of one file. It is the
template for a repository-type plugin with its own UI: copy this
directory, rename the plugin and its element, and keep the shape.

- `main.go`: the plugin's program. `plugin.Bundle` names the bundle's
  entry and languages; `plugin.Elements` declares the element
  `prx-editor-file`, the props it takes (`repo`, `path`, `readOnly`,
  `fontSize`), the event it sends (`dirty`), the access it needs
  (`editor:read`) and where the host mounts it (`file.editor`). Its page,
  `file`, draws the same element below the file's path. `main_test.go`
  checks describe.
- `src/`: the UI. `main.js` is the entry; `editor.js` the element;
  `languages.js` loads each language (Markdown, JavaScript and TypeScript)
  as a chunk the first time a file needs it; `worker.js` counts lines and
  words off the page's thread; `words.js` and `locales/` its words in
  English, German, French and Hebrew.
- `build.mjs` (`npm run build`): bundles `src/` with esbuild into `ui/`
  (the entry, its code-split chunks and the worker, a classic script),
  copies the locales, and writes the `ui` key at the end of
  `manifest.yaml`, each file with its SHA-256. The build is reproducible:
  `npm run check` fails when `manifest.yaml` doesn't list what it builds.
  Commit `manifest.yaml`; `ui/` is built.

## How it runs

The plugin is untrusted, as every plugin with a bundle is unless an admin
trusts it. The host serves `ui/` on an origin of its own under the
bundle's digest with `prx.FramePolicyFor`, and frames the element there,
sandboxed with `allow-scripts` alone. In the frame:

1. The frame document loads `ui/main.js`, which defines the element and
   calls `mountElement(connect())`: the bridge's host, reached over a
   port, and the element the context names, made once.
2. The element reads its file with `host.call("files/read", {path})` and
   saves it with `host.call("files/write", {path, text})` on Mod-s. Both
   are the plugin's own routes, which the host proxies with the viewer's
   identity; the frame never holds a credential.
3. It tells the host whether it holds changes (`emit("dirty")`, and a
   `dirty` element event the page may send to the plugin) and the file's
   name (`emit("title")`).
4. New props come as a new context and are set on the same instance: a
   new `fontSize` or `readOnly` keeps the document, the cursor and the
   undo history; only a new `path` reads another file.
5. A new theme or language comes as a new context too. The element sets
   the host's tokens as custom properties on the frame's root
   (`style.setProperty`) and reconfigures CodeMirror's theme compartment.
   It reads `--surface`, `--surface-2`, `--ink`, `--muted`, `--line`,
   `--accent`, `--selection`, `--font-mono` and `--font-sans`, each with a
   fallback.
6. The worker starts with `frameWorker(new URL("./worker.js",
   import.meta.url))`: a sandboxed frame can start a worker from a blob
   alone.

### Styles under the frame policy

`prx.FramePolicy` refuses `<style>` elements and `style` attributes, and
allows constructed style sheets and the CSSOM. CodeMirror puts its styles
in a `<style>` element when it draws into a document, and in
`adoptedStyleSheets` when it draws into a shadow root, so the element
draws into its own shadow root (`new EditorView({root: shadow})`). The
element's own styles are a constructed sheet too. CodeMirror sets inline
styles through the CSSOM (`style.cssText`), which the policy allows. So
the editor needs no `'unsafe-inline'`; the browser tests fail on any
policy violation.

## What a host does

- Install the plugin as any other: check `ui.bundle` against the release
  (`plugmanifest.CheckBundle`) and describe (`Bundle.Agrees`), and the
  element and its mount (`described.CheckElements`).
- At its `file.editor` point, for a viewer who holds `editor:read`, mount
  `prx-editor-file` framed with `framedElements({src, handlers,
  context})`. Pass `repo` and `path`, the props the point knows
  (`mount.Pass`), in `context.props` and as its fields. Set `readOnly`
  when the viewer lacks `editor:write`, and `fontSize` from the viewer's
  setting if the host has one.
- Answer `call` by proxying `files/read` and `files/write` to the plugin's
  routes, as the viewer. Show `dirty` (a marker on the tab, a question
  before leaving) and `title`.
- Send a new theme or language with `elements.update({theme, tokens,
  lang, dir})`.

## Develop

```sh
npm ci
npm run build                 # ui/ and manifest.yaml's ui key
go test .                     # describe
cd ../../js && npm run test:browser   # the editor framed, in each engine
```

The browser tests (`js/e2e/editor.spec.ts`) mount a page whose tree holds
the element through the browser client's `mount` and `framedElements`,
with the bundle served by digest on a second origin. They check that the
file is read and saved through `host.call`; that the document, the
selection and the undo history survive patches of the element's props and
of a sibling, in the same frame, never loaded again; that a new theme
reaches the frame; and that the chunks and the worker load with no
policy violation.
