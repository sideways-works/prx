# Hosting plugins

A host is any product that runs prx plugins and draws their pages. prx
leaves the look, the access model and the data to the host. The host
keeps the contract below, and the conformance kit (`hosttest`) checks it.

## Describe

`<program> describe` prints the plugin's describe answer. prx adds a `ui`
object to it (`prx.Described`):

- `protocol`: the contract's version, `prx.Protocol`; 2 from v0.2.0, 3
  from v0.3.0, where pages may hold the plugin's own elements. A `ui`
  without one is an older prx's, whose pages declare no props; one above
  the host's `prx.Protocol` is a newer prx's, whose contract the host
  doesn't know. The host refuses both;
- `pages`: each page's name, the access that opens it, the actions its
  elements send with the access each needs, and the props it takes;
- `mounts`: where pages, and the plugin's own elements, ask to appear
  (`nav`, a panel, a tab), the host deciding which places it has, each
  with the props it passes the page or element. A page's mount names it
  in `page`, an element's in `element`;
- `reads` and `functions`: what the browser may ask the plugin's process
  for, each with the access it needs;
- `requires`: every access the server code needs beyond a page's own;
- `module`, when the plugin ships custom elements for `prx.Embed`: the
  path of their script inside the plugin's release;
- `bundle`, when the plugin ships its own UI: the bundle's `entry` and the
  `languages` it ships words in (`plugin.Bundle`). The manifest's
  `ui.bundle` lists the files.
- `elements`, the plugin's own elements its bundle defines: each one's
  `tag`, the `props` and `events` it takes and sends, and the `access` a
  viewer needs for the host to mount it at a point.

A plugin declares its own accesses in its manifest (`permissions`, read
by `plugmanifest`). The host maps them onto its roles.

## Running the plugin

The host starts `<program> serve <socket>` and listens on the socket. Each
line is a JSON `prx.Frame`. The host starts a call (`call`, with the
call's name and its `prx.Call`) and the plugin answers it (`out`, a
`prx.Answer`, or `error`). Many calls share one connection, told apart by
their `id`.

The calls are:

| Call | When | What it carries |
|---|---|---|
| `ui` | a first render, an event, new props | the page, the caller, the language, the cells and data the host keeps, the event |
| `read` | the browser's worker lacks a read, or `ui.shows` | the read and its arguments |
| `notify` | an effect mounts, or a watched source changed | the effect and the changes |
| `source` | a page with a server run is open | the server run to join, for as long as the page is open |

The host keeps each open page's cells (`State`), the reads it rendered
from (`Data`, `DataErrors`) and its tree. It sends them back with every
call, so the plugin keeps nothing between calls. An answer carries the
new state and tree. `prx.Diff` and `prx.Apply` turn two trees into a
patch and back. Before the host keeps a tree it checks it with
`prx.Validate`: known elements only, links to the host's own paths or to
`https`, values that are keys, cells or plain scalars.

## Page context (props)

A page learns which record it is about through props: string values the
host passes in every call's `props` and in the worker's `env.props`. A
page declares the props it takes (`PageDef.Takes`), and describe lists
them on the page and on each of its mounts (`props`).

- The host passes a page the props it declares and drops every other.
  The runtime refuses a `ui`, `notify`, `source` or `read` call that
  carries a prop its page doesn't take (`prx.ErrProp`), and so does the
  browser's worker on `start` and `props`.
- A declared prop the point doesn't know is left out, and the page reads
  it as empty.
- When the address changes (another build, another pull request), the
  host sends the new props: a `ui` call with no state on the server, or a
  `props` op in the worker. The page draws anew from them.

The convention: a prop's name is lower snake case and names a record in
the host's own words, its readable name first and its id after with
`_id`, such as `repo` and `repo_id`. A point passes the props of the
records on its way down, so a nested point's props are its parent's plus
its own. For example, in one host a build's panel and tab (`build.panel`,
`build.tab`) pass `repo`, `pipeline` and `build`, and a job's tab adds
`node`; a point on no record, such as `nav` or `nav.main`, passes the
page's query plus `page` and `slot`. This is an example of the
convention, not a list: each host lists its points and their props in
its own plugin docs and maps its slots onto them; prx keeps no list.

## Host calls

While it answers a call, the plugin's server code may ask the host for
things. Each ask is a `prx.HostCall`, and the host answers each with a
`prx.HostAnswer`. Every host answers two calls:

- `page.require` (`prx.HostRequire`): does the viewer hold the access in
  `key`? Answer `true` or `false`.
- `page.cells` (`prx.HostCells`): a server run's new cells, in `body`.
  Keep them and push them to the page.

Every other call is the host's own: its records, its API, its actions.
A host publishes a client package for them (see the README). A call the
host doesn't offer is answered with an error, at once.

A call whose answer is `{"host": [...]}` asks for several host calls in
one round. The host answers them and calls again with `host_answers`, up
to eight rounds.

## Access

The host checks:

- a page's access before it opens the page;
- the access an element's action needs (`Props.Server[action]`) before
  the event reaches the plugin, refusing it otherwise;
- `page.require` when the plugin's server code asks.

The plugin never sees a token. `prx.Caller` names who is viewing and their
role, for words and nothing else.

## Roles

A plugin's manifest declares its permissions, each with the lowest role
that holds it by default:

```yaml
permissions:
  - {name: reports:read, description: Read the reports, default: viewer}
  - {name: reports:board, description: Show the reports on a wall board, default: display}
```

prx gives a role's name no meaning. The host passes its own roles to
`plugmanifest.Read`: `Order`, the roles it grants, lowest first, and `As`,
the other names it takes, each mapped to one of its roles or to none.
A default in neither is refused:

```go
var roles = plugmanifest.Roles{
	Order: []string{"viewer", "developer", "maintainer", "admin"},
	As:    map[string]string{"display": ""},
}

v, err := plugmanifest.Read(m.Kind, m.Extra, roles)
```

`roles.Holds(role, permission)` says whether a role holds a permission by
default: the default is that role or one below it. A default mapped to
none is held by no role. `plugmanifest.Extensions` checks a default's form
alone (lower-case words joined by dashes), so a plugin's own release
checks pass without knowing where it will run.

A plugin written for another host may name a role this host doesn't
grant, such as `display` above: a token kind for wall boards that reads
only the boards it names, not a person's role. A host without such a
token maps the name to none, so no one holds it by default and an admin
grants it by hand, or maps it to its own board token.

## Sources

An effect watches a `prx.Source`: a kind the host offers and what it
names. The host holds the subscription while the page is open, checks it
as the viewer, and sends the changes in a `notify` call. Which kinds exist
is up to the host. Its client package makes the sources, so a plugin never
spells a kind by hand.

## The browser

`@sideways-works/prx`, in `js/`, is the browser's side of this contract,
and imports no UI library: the page socket (`PageClient`), the patch
applier, the worker and its bootstrap (`worker.js`), and a renderer
(`mount`) that draws each element kind through an adapter of the host's
look (`setAdapter({components, tokens, theme})`), plain HTML where the
adapter has none. Its README lists the routes the host serves for it: a
page's first render, its events, and its socket. The rest of this section
is what it does, for a host that writes its own.

A plugin's WebAssembly build runs in a worker with no network. The host
loads it with Go's `wasm_exec.js` and:

- serves the worker's script from its own origin with the policy
  `default-src 'none'; script-src 'self' 'wasm-unsafe-eval'`;
- defines `prxPush(pageID, json)` before it starts the program: a page's
  own changes arrive there;
- defines `prxReady()`, which the program calls once it can take calls;
- calls `prxPlugin.call(json)` with a `prx.WorkerIn` and the page's id
  (`page_id`), and gets a `prx.WorkerOut` back.

The worker starts from the server's first render (`start`) and takes the
page over once its tree matches the server's. Tabs, filters and paging
then answer in the browser. A read the worker lacks comes back in
`needs`, and the host answers it with a `read` call. An event that needs
the server comes back in `send`, and the host sends it to the plugin's
process as a `ui` call.

## Secrets

The secrets an admin approved for a plugin are files, one per secret, in
the directory `PRX_SECRETS` names, or under `/run/prx/secrets` when it is
unset. `plugin.Secrets` reads them in server code alone.

## Embedded elements

`prx.Embed(element, label, data)` draws one of the plugin's own custom
elements. The script that defines them is a file of the plugin's release,
which the plugin names with `plugin.Module("web/graph.js")` and describe
says as `ui.module`. describe never carries a script's source, and the
plugin's manifest ships the file (`files`, `include` or `assets`).

The host:

- checks the path with `prx.CheckModule(release, path)` against the
  release it pinned and verified by checksum, as it unpacked it: a
  relative path inside the release, with no `.` or `..` element, ending
  in `.js` or `.mjs`, a regular file reached through no symbolic link. A
  plugin whose module fails it is refused at install. Pass the unpacked
  release as an `fs.ReadLinkFS`, such as `os.DirFS`: on another file
  system the check can't see links.
- serves that one file, and no other file of the release, as
  `text/javascript` with `X-Content-Type-Options: nosniff`, from the
  pinned release's bytes, never from describe or the plugin's process.
  The module is one bundled file: its imports are not served.
- loads it into a sandboxed frame (`sandbox="allow-scripts"`, no
  `allow-same-origin`) on an origin other than the page's, with no
  inline script or style, under `prx.FramePolicyFor(<that origin>,
  <the host's origins>)`: the element styles itself with constructed
  style sheets or the CSSOM. The frame holds no token and reaches no
  network but that origin. Such a frame's origin is opaque, so a `<script type="module">`
  fetches the module in CORS mode: the host answers it with
  `Access-Control-Allow-Origin: *` (the file is no secret: the frame may
  load it), or loads it as a classic `<script src>`, which needs none. A
  module script without the header fails without a word.
- hands `data` to the element as its `data` attribute, drawing it anew
  with each `data`. Only when `plugmanifest.Trust` places the plugin in the
  page (see "Untrusted by default") does the host mount the element in
  the page instead, and pass its `prx-change` events to the action the
  node names.

## A plugin's own UI: the bridge

A plugin's own UI, such as an editor, runs in a frame sandboxed with
`allow-scripts` alone, on an origin of its own, and reaches the page only
through `@sideways-works/prx/bridge` (its README has the API). The host's
side is `serve(handlers, context, {frame, origin})`:

- `call(route, body, signal)` proxies a route relative to the plugin's own
  routes, with the viewer's identity the host adds. The frame never holds
  a token.
- `navigate(href)` gets an address already checked: a path in the app or
  an http(s) address.
- `subscribe`, `toast` and `confirm` are the host's own topics, toasts and
  dialogs; `emit` hears `height`, `shows`, `dirty` and `title`.
- The frame's address names the host's origin as `#prx-host=<origin>`.
  The frame takes answers from that origin alone, and the host answers its
  own frame's window alone, from origin `"null"` when the frame is
  sandboxed.

## A plugin's own UI: the bundle

A plugin ships its own UI, such as an editor with its chunks, a worker
and WebAssembly, as a bundle its manifest lists:

```yaml
ui:
  bundle:
    entry: web/main.js
    files:
      - {path: web/main.js, sha256: 9f86d0…}
      - {path: web/chunk-3a1f.js, sha256: …}
      - {path: web/worker.js, sha256: …}
      - {path: web/locales/en.json, sha256: …}
```

Each path is relative and inside the release, with no `.` or `..`
element; the entry is a script among the files. The files go into the
plugin's zip. A `locales/<lang>.json` beside the entry ships the UI's
words in that language, and describe lists the languages
(`ui.bundle.languages`).

At install the host:

- reads the bundle with `plugmanifest.Read` (`Values.UI.Bundle`) and
  checks it against the release it unpacked and verified by checksum with
  `plugmanifest.CheckBundle(release, bundle)`: each listed file a regular
  file reached through no symbolic link, of its listed SHA-256. Pass the
  release as an `fs.ReadLinkFS`, such as `os.DirFS`.
- checks that describe names the same bundle with
  `bundle.Agrees(describe's entry, describe's languages)`.
- refuses the plugin when either fails.

The host serves the bundle:

- under a path of its digest (`bundle.Digest()`), such as
  `https://<digest>.plugins.example.com/` or
  `https://plugins.example.com/<digest>/`. A new release is a new path,
  so every answer is `Cache-Control: public, max-age=31536000, immutable`;
- on an origin of its own, never the host's: a host name of its own, as
  above, or a sandbox host. The UI's origin holds no cookie and no
  session, and sets none;
- the listed files alone, from the verified release's bytes, each with the
  type of its extension and `X-Content-Type-Options: nosniff`. Every other
  path answers 404, the release's other files included;
- the frame document, `prx.FrameDocument(entry)`, at the bundle's root;
- every answer with the policy `prx.FramePolicyFor(<the UI's origin>,
  <the host's origins>)`: prx's `FramePolicy`, the UI's origin beside
  each `'self'`, and `frame-ancestors`. `FramePolicy` allows scripts,
  workers and fetches from the UI's own origin alone, WebAssembly
  compiled there, and workers from blobs, and nothing else. WebKit
  matches `'self'` in a sandboxed frame against the frame's opaque
  origin, so without the UI's origin named it refuses the UI's fetches
  and workers;
- every answer with `Access-Control-Allow-Origin: *`: a sandboxed frame's
  origin is opaque, so its module scripts, chunks and fetches load in CORS
  mode. The files are no secret.

## Untrusted by default

A plugin that runs its own code in the browser is untrusted: one whose
manifest has `ui.bundle`, or whose describe names `ui.module` or
elements. Its UI and its elements:

- always mount in a frame sandboxed with `allow-scripts` alone (no
  `allow-same-origin`, no top navigation, no popups that escape it), on
  the bundle's origin, never in the host's page;
- reach the host only through the bridge, which never hands them a token.

Running them in the page takes two things, `plugmanifest.Trust`:

- the operator allows trust install-wide (`Allowed`), and can turn it off;
- an admin trusts this plugin with a per-plugin toggle (`Plugin`), after
  a confirmation that says its code then runs as each viewer, with their
  access.

`trust.Place()` says where to mount it: `InFrame` unless both hold. The
conformance kit fails a host that mounts the reference plugin's UI in the
page or on the page's origin without trust.

## The plugin's own element in a page

`prx.Element(tag, label, fields)` is a node of a described page that holds
one of the plugin's own custom elements: the page owns the layout and the
data, the element its canvas (an editor, a graph). describe lists the
elements the plugin declares (`ui.elements: [{tag, props, events}]`).

- At install, `described.CheckElements(name)`: each tag in the plugin's
  namespace (`<name>-…`), never `piperun-*`, with props that are no DOM
  property. Before keeping a tree, `prx.Validate` and
  `described.CheckTree(tree)`: every element is declared and set only with
  props it declares.
- The element is an opaque leaf. The host never draws, diffs or touches its
  children or shadow root. A patch sets its changed fields as properties
  on the same instance, found by its key, or replaces or removes the whole
  node. Nothing around it may move it: a frame that moves loads again.
  The browser client's `mount` keeps to this.
- Its events (`prx-event` with `{name, value}`) go to the plugin as the
  node's action, with `values.event` the name and `value` its JSON. State
  goes up only that way, and comes down only as fields.
- Untrusted (the default): the element runs in a sandboxed frame on the
  bundle's origin. The frame document loads the entry, which calls
  `mountElement(connect())`, and new fields reach it as a new context
  (`framedElements` in `@sideways-works/prx/bridge`).

## The plugin's own element at a mount point

An element can also be mounted by the host itself, like a page, at one of
its extension points: a file view's editor, a record's panel. The plugin
declares where and with what access:

```go
plugin.Elements(
	prx.DefineElement("acme-editor-file", "repo", "path", "readOnly").
		Needs("editor:read").
		Mount("file.editor", "", "Editor", map[string]string{"de": "Editor"}),
)
```

describe lists the mount in `ui.mounts` with `element` in place of `page`
(`{"point": "file.editor", "element": "acme-editor-file", "title":
"Editor", "props": ["path", "readOnly", "repo"]}`), its `props` the
element's own, and the element's `access` in `ui.elements`.

- At install, `described.CheckElements(name)` also checks each element's
  mount: an element it declares, with an access of the form
  `topic:action`, a point's name, a title, and the element's props.
- At a point, the host mounts the element only for a viewer who holds its
  access, and hands it the props the element declares that the point
  knows, dropping the others (`mount.Pass(known)`). Point props are
  strings named as in "Page context (props)"; a prop the point doesn't
  know, such as `readOnly` above, is the host's to set or leave out.
- Untrusted (the default), the element runs framed as in a page: the
  host calls `framedElements({src, handlers, context})` with the point in
  `context.point` and the passed props in `context.props`, and mounts
  `(tag, fields, send)` with the same props as its fields. New props at
  the same point are set on the same instance.

`examples/editor` is a whole plugin built this way, a CodeMirror editor
mounted at a file view's point; its README says what a host does for it.

## Conformance

Run `hosttest.Run` in the host's own tests against the host's real API,
with the reference plugin installed as any plugin is. The README lists
the checks.
