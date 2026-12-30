# prx

prx (patch-render-exchange) lets a plugin describe its pages in Go and leaves the drawing to the
product that hosts it. The same Go code renders on the server, runs in the
browser as WebAssembly, and keeps server work in the plugin's own process.
The host gives every page its theme, phone layout, right-to-left reading
and accessibility. A plugin sends no HTML, scripts or styles.

The name says how it works: the plugin sends a tree of abstract elements
and then patches to it, the host renders them and sends back what the
person did, and neither reaches into the other.

## Where it sits

- [plugkit](https://github.com/sideways-works/plugkit) is the plugin
  protocol under it: pinned releases checked by checksum, fetching,
  `describe`, and `manifest.yaml`.
- prx is the UI framework built on top: components and hooks, the server
  runtime, the browser's WebAssembly worker, the linter that keeps server
  code out of the browser, and the conformance kit for hosts.
- The host (any product that runs plugins) draws the elements with its own
  components, keeps each open page's state, checks who may do what, and
  answers the calls a plugin's server code makes for the host's data.

## Modules

One repository, one version line. Each tag `vX.Y.Z` comes with
`lint/vX.Y.Z` and `plugmanifest/vX.Y.Z`, so all three modules move together.
`js/package.json` names the same `X.Y.Z` before the tag: the tag publishes
the browser client at that version, and the publish refuses a tag that
names another.

| Module | What it holds |
|---|---|
| `github.com/sideways-works/prx` | elements, hooks, the runtime, `plugin`, `hosttest`. Standard library only, so a plugin can build it offline. |
| `github.com/sideways-works/prx/lint` | the analyzers, as a golangci-lint module plugin and as `prx-lint` for `go vet` |
| `github.com/sideways-works/prx/plugmanifest` | prx's keys in a plugin's `manifest.yaml`, read through plugkit |
| `@sideways-works/prx` (in `js/`) | the browser client: the page socket, the tree and its patches, the WebAssembly worker, and a renderer that draws through an adapter. Published to GitHub Packages at each tag. |

The repository is private. Fetch it with
`GOPRIVATE=github.com/sideways-works/*` and a git credential that can read
it.

## A plugin page

```go
func main() {
	plugin.Init(app,
		plugin.Locales(locales),
		plugin.Describe(map[string]any{"name": "orders", "kind": "extension", "version": "1.0.0"}),
	)
}

func app(*prx.Ctx) prx.Node {
	// prx:use-client
	return prx.Pages(prx.Page("counter", "orders:read", counter).Mount("nav", "", "Counter", nil))
}

func counter(c *prx.Ctx) prx.Node {
	// prx:use-client
	count := prx.UseState(c, 0)
	add := prx.UseServer(c, func(context.Context) error {
		count.Set(count.Get() + 1)

		return nil
	}, prx.Requires("orders:write"))

	return prx.Stack(
		prx.Heading(prx.T("title")),
		prx.Text(count),
		prx.Button(prx.T("add"), prx.OnClick(add)).Keyed("add"),
	)
}
```

- A page is a function of its hooks that returns a tree.
- `UseState` is a cell of the page's state, kept by the host between
  calls.
- `UseServer` runs in the plugin's process alone. It may hold connections
  (`plugin.Provide`, `prx.UseDependency`) and needs what it `Requires`.
- A function whose body starts with `// prx:use-server` is a server
  function. In the browser it becomes a call to the plugin's process.

[docs/writing-pages.md](docs/writing-pages.md) covers the rest: the
elements, effects and watches, server functions, words, dependencies,
secrets and the test kit (`plugin.NewKit`).

## Hosting plugins

A host implements four things. The [hosting guide](docs/hosting.md) has
the details.

1. **Sessions.** It runs the plugin's program, starts it with
   `serve <socket>`, and sends each page's calls (`prx.Call`: `ui`,
   `read`, `notify`, `source`) over the socket. Between calls it keeps
   the page's cells and the reads it rendered from, and it applies the
   patch of each answer.
2. **Access.** It checks a page's access before it opens the page. It
   checks the access an element's action needs (`Props.Server`) before it
   sends the event. It answers `page.require` (`prx.HostRequire`) with
   whether the viewer holds an access.
3. **State and data.** It answers `page.cells` (`prx.HostCells`) from a
   server run. It also answers the host calls it offers (`prx.HostCall`):
   its own records, its API, and the sources an effect may watch. A call
   the host doesn't offer gets an error, never a hang.
4. **The browser.** It loads the plugin's WebAssembly build in a worker,
   provides `prxPush(pageID, json)` and `prxReady()`, and calls
   `prxPlugin.call(json)`. `@sideways-works/prx` does this, and draws
   the page through an adapter of the host's look. A plugin's own UI
   reaches the host through the bridge alone, and the host MAY offer it
   named bridges of its own, declared in the bridge's handshake and
   checked on every call.

The host's data reaches plugins through a client package the host
publishes. That package marks itself `//prx:server-only` so the linter
keeps it in server code, and calls `plugin.Given` from its `init` so
constructors and `prx.UseDependency` can ask for its client:

```go
package myhost

//prx:server-only

func init() { plugin.Given(New) }

func (c *Client) Get(ctx context.Context, key string) (string, error) {
	return prx.Ask[string](prx.Transport(ctx, false), prx.HostCall{Call: "state.get", Key: key})
}
```

## Proving a host conforms

`hosttest` is the conformance kit. It ships a reference plugin
(`hosttest.App`, run as `hosttest.Main`) whose pages use every element
and every kind of event. A host installs that plugin the way it installs
any other, with the files of `hosttest.Release()` in its release and
`hosttest.ManifestUI()` in its manifest. It approves the plugin's own
code in the browser and grants it no trust (`hosttest.Approvals` looks at
the unapproved and trusted plugin on its own). It
grants `conformance:read` to both of the kit's viewers and
`conformance:write` to the writer alone.

The kit's tools and its own call come in a second plugin, the tools
plugin (`hosttest.ToolsName`, run as `hosttest.ToolsMain`), of kind
`operation` (`hosttest.ToolsKind`), with no pages, no UI of its own and no
release files, so a host that offers tools on plugins of that kind alone
installs it. A host that answers `hosttest.Operations` or
`hosttest.Rounds` installs it beside the reference plugin, as it installs
any plugin: its manifest declares the same two permissions, granted
alike. A host that offers tools on a plugin of any kind installs it as it
is, or, when it has no kind `operation`, as a kind of its own that may
have tools, such as `extension` (`hosttest.ToolsMainOfKind`). Like the
reference plugin, the tools plugin is for tests alone. Then the
host implements `hosttest.Host` over its own API and calls
`hosttest.Run`:

```go
func TestHostsPrxPlugins(t *testing.T) {
	hosttest.Run(t, myHost{server: start(t)})
}
```

The checks are:

- a first render holds the tree and its cells;
- a page needs its access;
- events change cells, on the server and where the page runs;
- an event without its access is refused before the plugin sees it;
- the plugin's own refusal reaches the page;
- each open page keeps its own state;
- every element in `prx.Types` reaches the page unchanged;
- a field that takes Markdown (`.Markdown()`) reaches the page as one,
  for the host to draw its markdown input;
- a page gets the props it takes and no other;
- new props draw the page anew;
- the module of the plugin's own elements comes from its release, and no
  other file of it does;
- the plugin's UI bundle is served under its digest: each listed file with
  its listed bytes, the frame policy, `nosniff`, immutable caching and
  CORS, the frame document at its root, and no file the bundle doesn't
  list;
- the plugin's own UI runs framed, sandboxed with `allow-scripts` and
  without `allow-same-origin`, on an origin other than the page's: its
  code approved, no admin trusts the reference plugin;
- the plugin's own element mounted at its point gets the props it
  declares and no other, and only a viewer with its access gets it;
- host calls are answered as the viewer;
- an event whose element or action isn't on the page as last drawn is
  refused as `invalid` before the plugin sees it;
- a refusal names its code (`prx.PageCode`), and the plugin's own refusal
  carries its words and no code;
- a tree that fails the host's checks (a link to a script's address, an
  element's undeclared prop, a tree over `prx.MaxTreeBytes`) isn't kept,
  and the page goes on.

Eight checks need an optional part of the host, and are skipped, saying
so, when the host doesn't answer it:

- `hosttest.Approvals`: own code draws a placeholder naming the plugin
  until an admin approves it; the bundle stays framed, inside a border
  naming the plugin, when the plugin is trusted; and a trusted module's
  element at a point mounts in the page where the host offers trust,
  framed where it doesn't;
- `hosttest.Bridges`, for a host that offers named bridges to a plugin's
  own UI: the bridges it offers check (`prx.CheckBridges`); a call the
  host names (`Bridges.Probe`) is answered for the writer; a call of a
  bridge it doesn't offer (`hosttest.UnofferedBridge`) is `unoffered`; a
  call the writer may make and the reader may not (`Bridges.Forbidden`,
  when the host has one) is answered and refused as `refused`, writer and
  reader in turn, twice, so a host that decides once for a call fails;
  and a call that needs what the plugin wasn't granted
  (`Bridges.Ungranted`, when the host has one) is refused for every
  viewer;
- `hosttest.Operations`, for a host that offers a plugin's tools: the
  tools plugin's reading tool (`hosttest.ReadTool`) and writing tool
  (`hosttest.WriteTool`), at `instance`, through the host's API. A tool
  runs at the place the host resolved; a caller without its access is
  refused as `forbidden`, input its schema refuses as `invalid`, each
  before the plugin runs and with no write made; an output its schema
  refuses is `failed`; a tool the plugin doesn't have is `not_found`; a
  writing tool's call without an idempotency key, or with one of another
  form, is `invalid`; one key runs a writing tool once and answers again
  what it answered, another input under it is a `conflict`; and a reading
  tool's write, asked in a round after another, is refused, the tool
  seeing both rounds' answers; and a writing tool that crashes once its
  write is answered runs again under its key, its write made once. The
  host names a write of the plugin's own records (`Operations.Write`) and
  counts the writes it made and the calls it started, so each refusal is
  seen to come before any call;
- `hosttest.Pins`: an event after the pin was removed ends the page as
  `gone`;
- `hosttest.Rounds`: the tools plugin's own call (`hosttest.CallRounds`,
  run as the host runs a route's or a receive's) that asks in two rounds
  gets both rounds' answers in the last. A host with more than one path
  that runs a plugin's own calls checks each of them;
- `hosttest.Session`, on a page: an event after the viewer signed out
  ends the page as `signed_out`;
- `hosttest.Again`, on a page: a page asked to render again
  (`{"again": true}`) keeps the cells the host holds;
- `hosttest.UIRequests`: the plugin's UI origin takes `GET` and `HEAD`
  alone (405 for the rest), answers 404 and never a redirect where it
  serves nothing (a route's path, an `/api/…` path, another pin's
  address), and sets no cookie and allows no credentials.

The bundle is served, and framed, on an origin of its pin's own: a host
name with a label that starts the bundle's digest, 32 hex digits or more
(a label holds at most 63 characters).

[Hosting](docs/hosting.md) is the contract these check, and lists what
no kit can check.

`hosttest`'s own test runs the kit against the smallest host there is, so
a failure in your host points at your host.

## The linter

```sh
go install github.com/sideways-works/prx/lint/cmd/prx-lint@latest
go vet -vettool=$(which prx-lint) ./...
```

Or add it to golangci-lint as a module plugin. [docs/linter.md](docs/linter.md)
lists the rules.

## License

Apache-2.0. See [LICENSE](LICENSE).
