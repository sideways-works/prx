# Changelog

prx's three modules (`prx`, `prx/lint`, `prx/plugmanifest`) share one
version line.

## v0.6.0

### Named bridges: a host's own calls for a plugin's own UI

- New: a host may offer a plugin's own UI named bridges, calls of its own
  beyond the plugin's routes. The host lists them in `serve`'s and
  `direct`'s handlers (`bridges: {<name>: (op, args, signal) => ...}`,
  each a `BridgeHandler`), and the bridge's handshake declares their
  names: the welcome carries `bridges`.
- The UI calls `host.bridge(name).call(op, args, opts)`, with the
  deadline and cancelation of every request, and `host.bridges()` names
  those offered. A call of a bridge the handshake didn't declare rejects
  in the frame as a `BridgeError` with the new code `unoffered`, and is
  never sent; one asked before the handshake waits for it. The host
  answers one that comes over the port all the same `unoffered`, before
  any handler runs, and tells `refused` (the host's log), since prx's own
  client never sends one. The handler's own refusal reaches the UI as
  `refused` with its words.
- A bridge's name is lower-case words joined by dashes, a call's
  lower-case words joined by dots, dashes or underscores, each at most 64
  characters, and a host offers one UI at most 32 bridges, none starting
  `prx-` (`prx.ReservedBridgePrefix`, kept for names no host offers),
  checked on both sides: `bridgeNameRefusal`, `bridgeCallRefusal` and
  `bridgesRefusal` in `@sideways-works/prx/bridge`, `prx.CheckBridgeName`,
  `prx.CheckBridgeCall` and `prx.CheckBridges` in Go, with the codes as
  `prx.BridgeCode` (`BridgeRefused`, `BridgeUnoffered`, `BridgeFailed`)
  and `prx.MaxBridges`.
- The handshake's version stays 1: a welcome without `bridges`, an older
  host's, offers none, and an older UI reads past them. A frame and a host
  of any version still meet.
- docs/hosting.md's "Named bridges" is the contract: the host checks, on
  every call, that the plugin was granted what the call needs and that the
  viewer may make it; a bridge never widens what the plugin declared or
  was granted, and never hands the UI a credential. prx names no bridge.
- hosttest: a new optional part, `Bridges` (`Offered`, `Probe`,
  `Forbidden`, `Ungranted`, `Bridge`, with `BridgeCall`, `Bridged` and
  `UnofferedBridge`). The kit checks the bridges offered and a call the
  host names (`Probe`) answered for the writer, a call of a bridge not
  offered `unoffered`, a call the writer may make and the reader may not
  (`Forbidden`) answered and refused, writer and reader in turn, twice,
  and a call beyond what the plugin was granted (`Ungranted`) refused for
  every viewer. `Forbidden` and `Ungranted` answer ok false for a host
  without such a call, and their checks are skipped, saying so; a host
  that doesn't answer `Bridges` has every check skipped.
- Fixed: a request asked before the handshake whose deadline passed, or
  that was canceled, before the host answered the hello was still sent
  once the port opened, so the host ran a call the UI was told had
  failed. It now never goes, nor does its cancel. This held for `call`
  since v0.3.0, and for every other request.
- A browser test frames a UI sandboxed on another origin that calls an
  offered bridge, an unoffered one (never reaching the host) and a refused
  call, in Chromium, Firefox and WebKit.
- The reference plugin's bundle carries the new bridge (`ui/bridge.js`,
  rebuilt by `npm run reference`), so its digest changes, and so does
  the editor example's, whose manifest lists the files it now builds.

Migrating a host:

- Nothing changes for a host that offers no bridges: its welcome names
  none, and every UI's bridge calls reject as `unoffered` in the frame.
- To offer bridges, add `bridges` to the handlers, check each call in the
  host's own request context as hosting's "Named bridges" says, document
  them beside the host's own calls, and answer `hosttest.Bridges`.
- A host that pinned the reference bundle's digest or `ui/bridge.js`'s
  sha256 in a test takes the new ones from `hosttest.BundleFiles()`.
- A host that switches over `BridgeError.code` meets one more code,
  `unoffered`.

Migrating a plugin:

- Nothing changes. To use a host's bridge, call
  `host.bridge(name).call(op, args)` and handle `unoffered` for a host
  that doesn't offer it.

## v0.5.2

### js: the worker takes a page over once the host answered

- Fixed: `PageClient` handed a page to the plugin's worker while an event
  sent to the server waited for its answer. The answer then reached the
  worker as cells and overwrote what changed in the browser since: a box
  ticked there came undone. The worker now takes the page over only once
  every message the server was sent has its answer, and tries again by
  itself as soon as the last one arrives, from the cells it brought.
- Fixed: a takeover whose cells changed while the worker started handed
  over the cells from before; it tries again from the new ones.
- An answer to an event numbered before the worker took the page over no
  longer reaches the worker, so it can't overwrite the worker's cells.
- A takeover tried again from a render whose reads have moved on leaves
  the page on the server, rather than failing it, when the trees differ;
  the next render tries again.

## v0.5.1

### hosttest: the tools come in a plugin of kind operation

- Fixed: the reference plugin, of kind `extension`, listed the kit's two
  tools, so a host that offers tools on plugins of kind `operation` alone
  refused to install it, and every check failed before any ran.
- New: the tools plugin, the reference plugin's twin of kind `operation`
  (`hosttest.ToolsName`, `hosttest.ToolsKind`, `hosttest.ToolsApp`,
  `hosttest.ToolsOptions`, `hosttest.ToolsOptionsOfKind`, run as
  `hosttest.ToolsMain`, `hosttest.ToolsMainOfKind` or the
  `prx-conformance-tools` command), with `hosttest.ReadTool`,
  `hosttest.WriteTool` and `hosttest.CallRounds`, and no pages, mounts,
  UI of its own or release files. Its tools need `conformance:read` and
  `conformance:write`, which its manifest declares as the reference
  plugin's does. It is for tests alone.
- Breaking, in a patch release, for every user of `hosttest`:
  `hosttest.Options()`, `hosttest.App` and `hosttest.Main` no longer have
  the tools (`hosttest.ReadTool`, `hosttest.WriteTool`) or the
  `conformance.rounds` call. Code that expects them there, in its describe
  or its install, finds them in `hosttest.ToolsOptions()` alone.
- Breaking, and seen only at run time: a host's `Operations.Operate` and
  `Rounds.Handled` still compile, but sent to the reference plugin they
  reach a plugin without the tools or the call. A host that answers
  either installs the tools plugin beside the reference plugin, as it
  installs any plugin, grants its accesses as it grants the reference
  plugin's, and sends `Operate` and `Handled` to it
  (`prx-conformance-tools.record.read`, `prx-conformance-tools.record.write`).
  A host that offers tools on a plugin of any kind installs it as it is,
  or, when it has no kind `operation`, as a kind of its own that may have
  tools, such as `extension`, run as `hosttest.ToolsMainOfKind`.
- A host that answers neither installs the reference plugin alone, as
  before.

## v0.5.0

### Operations: a plugin's tools

- New: `prx.CallOperation`, the call that runs one of a plugin's tools,
  with `prx.OperationCall` (protocol, tool, input, place, caller,
  idempotency key, host answers) and `prx.OperationAnswer` (exactly one of
  an output, host calls, or an `prx.OperationError` with its code).
- New: describe's `mcp` (`prx.MCP`: `protocol`, `prx.OperationProtocol`,
  which moves apart from `prx.Protocol`, and `tools`, each a
  `prx.ToolInfo`) and `plugin.Tool`, which lists a tool and answers its
  calls. The runtime answers `failed` for a call the host should have
  refused (another operation protocol, a place of another kind, a writing
  tool without an idempotency key, input its schema refuses) and for a
  tool's answer that breaks the contract, and reads an unknown error code
  as `failed`.
- New: `prx.Schema` (`prx.ParseSchema`, `Fits`), a validator of the
  closed part of JSON Schema 2020-12 a tool's schemas are written in:
  no `$id`, no `$ref` outside the document, no `pattern`, within
  `prx.MaxSchemaBytes` and `prx.MaxSchemaDepth`.
- New: the checks a host makes, `prx.ToolInfo.Check`, `prx.CheckTools`,
  `prx.MCP.Check` (against the host's places, the manifest's permissions
  and writes), `prx.ToolSchemas` (`CheckInput`, `CheckOutput`),
  `prx.OperationAnswer.Check`, `prx.OperationCodeOf` and
  `prx.CheckIdempotencyKey`, and the bounds they keep.
- New: `plugin.Kit.Operate` runs a tool's rounds in a test.
- Hosting: "Operations" is OPTIONAL for hosts and says what one that
  offers tools checks at install, before and after each call, for writes,
  idempotency and audit; places are each host's own, prx checks their
  form.
- hosttest: the reference plugin has a reading and a writing tool
  (`hosttest.ReadTool`, `hosttest.WriteTool`), and `hosttest.Operations`
  (`Operate`, `Write`, `Writes`, `Calls`) checks a host that offers them,
  a crash after a write and its retry under the same key included. A
  host that doesn't offer operations installs the reference plugin as
  before.
- Values a schema checks, and schemas, that name one key twice in an
  object are refused; a check's work is bounded.
- `plugin.Handle` refuses the `operation` call, which belongs to
  `plugin.Tool`.

### Every round's host answers

- Breaking: a handler of rounds (`plugin.Handle`: a route, a receive)
  gets in each round's `host_answers` the answers of every round so far,
  not the last round's alone: over the socket it got only the last
  round's, so one that asked in two rounds lost the first round's. An
  answer of the same call and id takes the place of the one before, and
  the runtime names an ask without an id by what it asks, so an ask
  repeated each round is kept once. A handler that read
  `host_answers[0]` as its round's answer finds its answers by call and
  id instead. A host that runs a call on the command line MUST send every
  round's answers, and `hosttest.Rounds` checks it (`hosttest.CallRounds`).

## v0.4.2

### A socket-first page renders again

- Fixed: `socketFirst` carried a person's events alone, so a page on it
  never sent `{id, again: true}`, which every host MUST answer (hosting,
  "Page lifetime"): its reads went stale and its signed links expired.
  It now sends a render again as `{id, again: true}`, once the page
  rendered on the socket, and nothing while it opens again. It still
  carries no cells, reads or props.
- New: `PageClient.renderAgain()` asks for a render again at once, as when
  a page shows again after a while hidden or its network came back. It
  answers the request's id, or undefined while the page opens again or
  once it ended, and the next render again on its own comes a full
  `again` later.
- Socket-first hosts: a page now sends `{id, again: true}` every four
  minutes (`again`, 0 never). Answer it with a `ui` call from the cells
  you hold, without the answers you hold, and send a `patch` carrying its
  `id` and the next `seq`. A host that refuses messages it doesn't know
  sets the page's `state.refused` every four minutes until it does.
- New: `plugin.KitPage.Again` renders a kit's page again from its cells
  and reads anew, as a host answers `again`.
- hosttest: `Again`, an optional part on a page, asks for the page again;
  a new check says a page rendered again keeps the cells the host holds.
  A host that renders it from scratch fails it.
- The wire and `prx.Protocol` stay as they are.

## v0.4.1

### A field that takes Markdown

- New: `Node.Markdown()` makes a field take Markdown, as `.Number()` and
  `.Multiline()` set their kinds: the field's `input` is `markdown`, and
  the host draws its markdown input there, an editor with its preview.
  The form gets the Markdown source. A plugin that set
  `Props.Input = "markdown"` by hand gets the same tree from the builder.
- hosttest: the elements page has a Markdown field (`KeyMarkdownField`),
  and a new check says it reaches the page as one, `input` and all. A host
  that keeps only the props it knows fails it.
- Nothing to change in hosts that pass a field's props on. The wire, the
  browser client and `prx.Protocol` stay as they are.

## v0.4.0

### A page's transport

- New: `PageClient` takes a `transport`, how it reaches the page's host.
  The client keeps what it draws (the tree, pending and chosen events,
  patches, the worker and its takeover, the refusal checks); the
  transport opens the page, says who the viewer is, carries what the page
  sends, and matches each answer to its event, by `seq` and `event` or by
  `id`, as its wire says. Two come built in:
  - `requestFirst({base, token})`, the default and today's flow: the
    first render from `GET base`, the page socket `base/live` opened with
    `{token, page, lang, props}`, patches numbered by `seq` (a gap, a
    repeat or a patch with none renders anew),
    `POST base/events` with live updates off, and the worker's reads.
    `new PageClient({base, token, ...})` still means it.
  - `socketFirst({url, credentials: "cookie", probe})`: one socket per
    open page, opened with the browser's cookies and nothing sent first.
    Its first message is the render; events carry an `id` the answer
    echoes; a push is a `patch` with none; `problem` is the plugin's
    refusal, `refused` (with a `code`) the host's; `{type: "error", code}`
    ends the page. Patches are numbered as requestFirst's are: the
    render's `seq` (0 when it has none) is the base, and each `patch`,
    and each `problem` with ops, carries `seq` one past the last. One that
    skips a number, repeats one or has none means a change was lost: the
    page drops the socket, applies nothing more from it, and opens again,
    and the host renders it anew. Any other close opens the page again, for as long as
    it takes, backing off up to 15 seconds. A close before the host said
    anything, `tries` times in a row (3), calls `probe`, which says why
    the host refused the upgrade (the browser hides the status): a code
    ends the page; undefined, or a failure, can't tell (the network is
    down, the host restarts), and the page keeps trying and asks again
    after as many closes. Without a probe it keeps trying. It carries
    events alone: new props open the page again at the address `url`
    makes of them, which must carry them, encoded as the host reads them;
    it sends no render again, cells or reads, so no worker takes the page
    over. `socket` makes the WebSocket for a test.
- New: one shape for refusals and ends, whatever the transport.
  `PageError` is `{code, message?}` and `PageErrorCode` one of
  `signed_out`, `forbidden`, `gone`, `invalid` and `failed`; a code a host
  sends, or a probe answers, that prx doesn't know is `failed`, and
  `message` is the host's own words, for a log. Close codes 4401, 4403
  and 4404, `{type: "error", code}` and a refused upgrade all end the
  page as one: `state.ended`, with `state.failed` set, and a worker that
  held the page lets it go.
- New `PageState` fields, all optional: `ended`; `refused`, the code of
  the last refused event when the host gave one; `reconnecting`, the page
  renders anew once its connection is back; `extra`, the last render's
  fields prx doesn't read (a host's own, such as where the plugin's UI is
  served). A render clears `notice` and `refused`.
- `ClientOptions.page` and `props` are optional (`page` names the page to
  the worker; without it no worker takes the page over). `base` is
  required only without a `transport`.
- `Transport`, `Connection` and `Sink` are exported for a host with
  another handshake, with `pageErrorCode` and `closeError`. A transport
  says whether it `moves` a page to new props and whether it carries a
  `worker`'s cells and reads; without that, no worker takes a page over
  even when the render names a build.
- requestFirst also ends the page on an `{type: "error", code}` message
  on its socket, and renders it anew after a patch, or an answer with
  ops, that has no `seq` (it dropped their ops before); nothing else
  about its flow changes.
- The messages keep their shapes; a socket-first host adds `seq` (see
  below). `prx.Protocol` stays 3.
- Tests: `js/test/transports.test.ts` runs the same checks against a fake
  host of each wire (first render, an event and its patch, a push, the
  plugin's refusal, the host's refusal, each end, a dropped connection,
  a patch whose `seq` skips, repeats or is missing, a page refused before
  it opens), and each transport's own.

Migrating a host:

- A host that speaks requestFirst needs nothing: `new PageClient({base,
  token, page, props, lang})` works as before. A patch it sends without
  a `seq` now renders the page anew; its ops were dropped before. To show why a page ended,
  read `state.ended?.code` rather than `failed` alone.
- A host whose page socket is opened with cookies and draws first, and
  which wrote its own client for it, numbers its patches, then drops that
  client. The render carries `seq`, the base (0 when it has none), and
  each `patch`, an event's answer with no ops included, and each
  `problem` with ops, carries `seq` one past the last the socket sent.
  Number them where the socket writes them, under the lock that orders
  the writes, so that a push and an event's answer go out in the order
  of their numbers. Without `seq`, every patch renders the page anew.
  Then:

  ```ts
  const client = new PageClient({
    transport: socketFirst({
      url: ({ lang }) => pageSocketAddress(plugin, page, place, lang),
      credentials: "cookie",
      // only a 401 is signed out; a 5xx or a network error can't tell
      probe: async () => {
        const r = await fetch("/api/v1/user");
        return r.status === 401 ? "signed_out" : r.ok ? "gone" : undefined;
      },
    }),
    lang,
  });
  mount(el, client, { lang, elements, adapter });
  ```

  Then read the render's own fields (such as where the plugin's UI is
  served) in `state.extra`, the codes in `state.ended?.code` and
  `state.refused?.code`, and `state.reconnecting`. A new place is a new
  client, or `setProps`, which opens the page again. Two behaviours may
  differ from such a client: an event sent after a dropped connection
  waits for the new socket's render (`send` answers undefined until
  then), and a push that is a `patch` clears `notice` and `refused`, as
  requestFirst's does.
- A host with another handshake implements `Transport` and passes it.

### The bundle scan

- New: `prx/lint/bundlescan`, which reads a plugin's own code for the
  browser (its bundle's scripts, its module) as tokens, without running
  it, and says which browser APIs it uses: the network (fetch,
  XMLHttpRequest, WebSocket, EventSource, sendBeacon, WebRTC,
  WebTransport), storage (localStorage, sessionStorage, IndexedDB, the
  Cache API), cookies, code from strings (eval, Function, a timer given a
  string), dynamic imports (import(), importScripts), postMessage to
  another window outside prx's bridge, and service workers.
- `Scan(release, paths)` answers an `Advice`: per file and API its kind,
  how many times, and the first places, each with a byte offset, a line
  and an excerpt. Kinds are codes (`network`, `storage`, `cookies`,
  `code-from-strings`, `dynamic-import`, `messages`, `service-worker`), so
  a host words them in its reader's language. Comments, strings, template
  text and regular expressions are not counted; the bridge's own hello to
  the host is not counted, and `Advice.Bridge` says it is there.
- It is advice for the admin who approves the code, shown at install,
  never a gate: code can hide what it uses, so a clean scan proves
  nothing. The package needs nothing beyond the standard library.

### The contract's checks

- New: `prx.PageCode` and its five codes (`CodeSignedOut`,
  `CodeForbidden`, `CodeGone`, `CodeInvalid`, `CodeFailed`), the same over
  every transport, and `prx.MaxTreeBytes` (1 MiB), the largest tree a host
  keeps as JSON.
- Breaking: `plugmanifest.Trust.Place` takes the kind of own code
  (`OwnBundle`, `OwnElement`, `OwnModule`). A bundle and an element are
  always framed; only a module runs in the page, and only when the
  operator allows trust and an admin trusts the plugin.
- `hosttest`: `Outcome.Code` is the code the host sent; `Frame` gains
  `Placeholder` and `Label`. New checks: host calls answered as the
  viewer (the `asks` page), an event off the page refused as `invalid`,
  refusals naming their code, trees the host's checks refuse not kept
  (the `checked` page). Optional parts, each skipped with a note when a
  host doesn't answer it: `Approvals` (a placeholder before approval, a
  trusted bundle still framed, the plugin's name on the border), `Pins`
  (a removed pin ends the page as `gone`), `Session` (a signed-out
  viewer's page ends as `signed_out`) and `UIRequests` (the UI origin
  takes GET and HEAD alone, serves no route, redirects nowhere, sets no
  cookie).
- Breaking: the bundle is served and framed on an origin of its pin's
  own, a host name with a label that starts the bundle's digest (32 hex
  digits or more; a label holds at most 63 characters). A shared origin
  with the digest in the path fails. Every UI answer is checked to allow
  no credentials.
- `Approvals.TrustedModule`: a trusted plugin's module element at a point
  (a panel, a page of its own) mounts in the page where the host offers
  trust, framed where it doesn't. `OwnModule` covers it.

Migrating a host:

- Call `trust.Place(plugmanifest.OwnModule)` where you placed a module,
  and frame bundles and elements always.
- Set `Outcome.Code` from what your page's socket says, and refuse an
  event whose element or action isn't on the page as `invalid`, before the
  access check.
- Check a tree's size against `prx.MaxTreeBytes` before you keep it.
- Answer `Approvals`, `Pins`, `Session` and `UIRequests` where you can.
- Serve each pin's UI on an origin of its own, named by its digest,
  never shared.

## v0.3.1

### A framed element's frame shrinks

- Fixed: `mountElement` told the host the frame's height from the root's
  `scrollHeight`, which never falls below the frame's own height, so a
  frame sized by the `height` emit grew but never shrank. It now measures
  the document's own box (its body and margins), watches the body as well
  as the root, and tells a height only when it changed.
- Browser tests (`js/e2e/element.spec.ts`) mount an element framed with
  `framedElements` and `mountElement`, and check that the frame follows it
  down as well as up, in Chromium, Firefox and WebKit.

Migrating a host:

- Nothing changes: keep sizing the frame from the `height` emit
  (`framedElements` does). A frame now shrinks when its element does.

Migrating a plugin:

- Nothing changes for a UI that calls `mountElement`. A UI that styles
  `html` or `body` to the frame's full height (`height: 100%`) keeps the
  frame at its height: size the content instead.

### The reference plugin's card shows in its frame

- Fixed: the reference plugin's bundle entry (`hosttest`'s release,
  `ui/main.js`) defined its elements but never mounted one, so a host
  that framed `prx-conformance-card` showed an empty frame. Framed, the
  entry now calls `mountElement(connect())`; in a page that trusts the
  plugin it doesn't.
- The bundle carries the bridge it imports, `ui/bridge.js`, built from
  `js/src/bridge` by `npm run reference` in `js/`; a unit test fails when
  the file differs from what the source builds. `esbuild` (0.28.2, the
  editor example's) is a dev dependency of `js/`.
- A browser test (`js/e2e/reference.spec.ts`) frames the reference
  bundle with `framedElements` and checks the card shows its props, takes
  new ones, and sends its `change` event to the page.

Migrating a host:

- The reference bundle lists one more file, `ui/bridge.js`, so its digest
  changes. A host that installs it from `hosttest.Release()` and
  `hosttest.ManifestUI()` needs nothing else; a host that pinned the
  bundle's digest or file list in a test takes the new ones.

### The editor example fills its frame

- The editor example's browser tests check that the editor takes its
  frame's whole width and the frame the editor's whole height, at 390px
  and at 1280px, in each engine. They pass without a change to the
  example. An editor that looked half its frame's width and height in a
  headless Chromium screenshot at a device scale of 2 measured its
  frame's full size inside the frame, and drew full width in Firefox.

Migrating a host:

- Nothing changes. To check a framed element's size, measure it inside
  the frame (`getBoundingClientRect`), not from a screenshot alone.

## v0.3.0

### The bridge

- New: `@sideways-works/prx/bridge`, a typed RPC between a plugin's own UI
  and the page that mounts it, over a MessagePort. Each request has an id
  and a deadline (`deadline`, 30 seconds unless the caller names one) and
  can be canceled (`signal`); the host's handler gets an `AbortSignal`
  that aborts with it.
- The UI's side, `connect()`: `context()`, `onContext`, `call(route,
  body)`, `subscribe(topic, on)`, `navigate(href)`, `toast`, `confirm`,
  and `emit` for `height`, `shows`, `dirty` and `title`. `frameWorker(url)`
  starts a worker in a sandboxed frame, where the browser refuses one
  started from an address.
- The host's side, `serve(handlers, context, {frame, origin})`, wires the
  UI to the host's own fetch and auth. `call` reaches the plugin's own
  routes, relative to them; the host adds the viewer's identity, so the UI
  never holds a credential. `served.update` sends a new theme, language or
  props at once.
- Origins are checked on both sides: the frame says hello to the host
  origin its address names (`#prx-host=<origin>`) and takes an answer only
  from its parent at that origin; the host answers only its own frame's
  window from the origin it expects (`"null"` for a sandboxed frame), each
  load with a new port. Both sides check each request again: a route
  relative to the plugin's own (no scheme, no `.` or `..`), an address
  that is an app path or http(s), a value of the right kind for each
  emit.
- The same API in a page that trusts the plugin: `direct(handlers,
  context)` and `attach(element, host)`; `connect(element)` finds the
  host attached to the element or one around it.
- Tests in jsdom, and in Chromium, Firefox and WebKit with Playwright
  (`npm run test:browser`), framing the UI sandboxed on another origin.
  `ci/pipeline.yml` runs them in Playwright's image.

Migrating a host:

- Nothing changes for pages. To mount a plugin's own UI, frame it
  sandboxed (`allow-scripts`, no `allow-same-origin`) with
  `#prx-host=<your origin>` in its address, and call `serve` before the
  frame loads, with your fetch, auth, router, toasts and dialogs. Size the
  frame from the `height` emit.
- Pipeline owner: set the pipeline again for the new `browser` task.

### A plugin's own UI is a bundle, served by digest

- New manifest key, `ui.bundle: {entry, files: [{path, sha256}]}`, read by
  `plugmanifest` (`Values.UI.Bundle`). Each path is checked as a module's
  (relative, inside the release, no `.` or `..`, no control character),
  listed once; the entry is a script among them. The files go into the
  plugin's zip.
- `plugmanifest.CheckBundle(release, bundle)`: each listed file a regular
  file reached through no symbolic link, of its listed SHA-256.
- `Bundle.Digest()` names the bundle, the path a host serves it under;
  `Bundle.Languages()` are its `locales/<lang>.json` beside the entry;
  `Bundle.Agrees(entry, languages)` checks describe against the manifest.
- `plugin.Bundle(entry, languages...)`: describe says
  `ui.bundle: {entry, languages}`. A `ui` object that carries `bundle` is
  refused (`prx.ErrBundle`).
- `prx.FramePolicy` is the policy for every answer of a plugin's UI:
  `script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:;
  connect-src 'self'`, under `default-src 'none'` with the bundle's own
  styles, images and fonts. `prx.FramePolicyFor(origin, ancestors...)`
  is what a host sends: the UI's origin beside each `'self'`, as WebKit
  matches `'self'` in a sandboxed frame against its opaque origin, and
  `frame-ancestors`, the host's origins. The browser client exports the
  same as `framePolicy` and `framePolicyFor(origin, ...ancestors)` from
  `@sideways-works/prx/bridge`.
- `prx.FrameDocument(entry)` is the document at the bundle's root that
  loads its entry, with no inline script.
- Untrusted by default: a plugin with a bundle, a module or elements runs
  in a sandboxed frame on the bundle's origin, never in the page, unless
  the operator allows trust and an admin trusts the plugin
  (`plugmanifest.Trust{Allowed, Plugin}.Place()`).
- hosttest: two new `Host` methods, `UI(tb, path)` (what the host serves
  the plugin's UI at a path of its release, `""` for the frame document)
  and `Frame(tb)` (how it mounts the reference plugin's UI). Two new
  checks: the bundle is served under its digest, its listed files alone,
  each of its digest, with the frame policy, `nosniff`, immutable caching
  and CORS; and the UI runs framed, sandboxed without
  `allow-same-origin`, on an origin other than the page's. The reference
  plugin has a bundle (`hosttest.BundleEntry`, `hosttest.BundleFiles()`,
  `hosttest.ManifestUI()`).

Migrating a host:

- Read `ui.bundle` and, at install, check it with
  `plugmanifest.CheckBundle` against the verified release and
  `Bundle.Agrees` against describe's `ui.bundle`. Refuse the plugin when
  either fails.
- Serve the bundle from an origin of its own, under its digest, the listed
  files alone, with the headers in docs/hosting.md and the frame document
  at its root.
- Mount a plugin with a bundle, a module or elements in a frame sandboxed
  with `allow-scripts` alone, on that origin, unless `Trust.Place()` says
  `InPage`. Add the per-plugin trust toggle, with its confirmation, and the
  install-wide setting that turns trust off.
- hosttest: install the reference plugin with `hosttest.ManifestUI()` in
  its manifest, and implement `Host.UI` and `Host.Frame`.

### The plugin's own element in a page

- New: `prx.Element(tag, label, fields)` draws one of the plugin's own
  custom elements, defined by its bundle's entry. Each field is set as the
  element's property: words, a plain value or a cell, so server state
  feeds it. `Node.OnElement(prx.OnElement(func(prx.ElementEvent)))` gets
  its events, each a name and a JSON value.
- The element is an opaque leaf. prx never draws or diffs inside it, its
  children or its shadow root. A patch changes its fields, set as
  properties on the same instance (keyed), or replaces or removes the
  whole node. State goes up only through its events into the page's
  cells, and down only as fields.
- The plugin declares its elements: `plugin.Elements(prx.DefineElement(tag,
  props...).Sends(events...))`. describe lists them as `ui.elements: [{tag,
  props, events}]`.
- Checks:
  - `prx.CheckTag(plugin, tag)`: a custom element's name in the plugin's
    namespace (`<plugin>-…`), never `piperun-*` (`prx.ReservedPrefixes`).
  - `ElementInfo.Check` refuses props that are DOM properties
    (`innerHTML`, `on…`, `style`…).
  - `Described.CheckElements(plugin)` at install: each declared tag in
    the namespace, once, and a bundle that defines them.
  - `Described.CheckTree(tree)`: every element in a tree is declared and
    set with props it declares.
  - `Validate` refuses an element or embed whose tag isn't a custom
    element's or is one of the host's look, an element with children, and
    fields on any other kind.
- `prx.Protocol` is 3.
- Browser client:
  - `mount(root, client, {elements})` mounts each element once per key
    through `elements` and sets only the changed fields on it. Layout
    elements around it keep their DOM when a sibling changes, so it never
    moves; a frame that moved would load again.
  - `inPage` mounts in the page (trusted). Without `elements`, the element
    stands as its label.
  - `@sideways-works/prx/bridge` adds `framedElements({src, handlers,
    context})`, which mounts each element in a sandboxed frame and passes
    new fields as a new context. In the frame, `mountElement(host)` makes
    the element once and sets the changed fields on it. Context has
    `element: {tag, fields}`; `host.event(name, value)` carries its events
    up.
- hosttest: the reference plugin declares `prx-conformance-card`
  (`hosttest.ElementTag`, props `hosttest.ElementProps`), which its
  bundle's entry defines. Its `elements` page holds one, its count a cell.
  The every-element check wants it a leaf with its declared props.

Migrating a host:

- Accept `ui.protocol` 3, and refuse a plugin whose describe fails
  `CheckElements(name)`. Check each tree with `Validate` and
  `described.CheckTree`.
- Draw `element` nodes:
  - an untrusted plugin's in a sandboxed frame on the bundle's origin,
    with `framedElements` or sideways-ui's `piperun-plugin-frame`;
  - a trusted one's with `inPage`.
  - Send their events to the plugin as the node's action, with the
    event's name in `values.event` and its JSON in `value`.
- hosttest: draw the reference plugin's element; its `elements` page now
  holds one.

Migrating a plugin:

- Declare each element with `plugin.Elements`, define it in the bundle's
  entry, and call `mountElement(connect())` there when it runs in a frame.

### The plugin's own element at a mount point

- An element mounts at one of the host's points as a page does:
  `prx.DefineElement(tag, props...).Needs(access).Mount(point, slot,
  title, titles)`. describe lists the mount in `ui.mounts` with `element`
  in place of `page`, and `props` the element's own; `ui.elements[]`
  carries the `access` a viewer needs there. A page's mount reads as
  before. The contract stays `prx.Protocol` 3.
- `MountInfo.Element` names the element; `MountInfo.Page` is now
  `omitempty`, set on every page's mount.
- Checks: `plugin.Elements` and `Described.CheckElements` refuse an
  element that mounts without an access, an access not written
  `topic:action`, and a mount at a point that's no name, without a title,
  naming an element the plugin doesn't declare, naming a page too, or
  passing props other than the element's (`ElementInfo.CheckMount`).
- `MountInfo.Pass(known)` is what a host passes at a mount, of the props
  its point knows.
- An element's prop may be written in lower snake case too, as a point's
  props are (`repo_id`); the browser client takes such fields.
- hosttest: the reference plugin declares `prx-conformance-panel`
  (`hosttest.PanelTag`), which takes `item`, needs `conformance:write`
  and mounts at `record.panel` (`hosttest.PointPanel`). Breaking: a new
  `Host` method, `Component(tb, tag, as, props)`, answers the props the
  host hands the element it mounts at its point for a viewer, or ok false
  when it refuses the viewer. The new check: the writer gets `item` alone
  (`other` dropped), and the reader, without `conformance:write`, is
  refused.

Migrating a host:

- Read element mounts from `ui.mounts` (`element` set, no `page`) and
  check them with `CheckElements`. A host that read `page` on every mount
  skips or handles the ones with `element`.
- At a point, mount the element only for a viewer who holds its access,
  with `mount.Pass(known)` as its frame's `context.props` and its fields.
- hosttest: implement `Host.Component`.

Migrating a plugin:

- Declare where an element mounts with `.Needs(access).Mount(...)`; the
  props it declares are what the point passes it.

### The editor example

- New: `examples/editor`, a plugin whose own UI is a CodeMirror 6 editor
  of one file: the template for a repository-type plugin. Its bundle is
  an entry, chunks loaded as a file needs them and a classic worker,
  built with esbuild (`npm run build`), which writes the manifest's
  `ui.bundle` with each file's SHA-256; `npm run check` fails when the
  manifest doesn't list what the build makes. Its element,
  `prx-editor-file`, mounts at `file.editor`, reads and saves its file
  through `host.call`, emits `dirty` and `title`, and follows the theme.
  It runs under `prx.FramePolicy` as it is: it draws into a shadow root,
  where CodeMirror's styles go into constructed style sheets.
- `framedElements` answers a `FramedElements`: the same function, with
  `update(context)` that tells every frame it mounted a new page context
  (a theme, tokens, a language), each keeping its own element, and that
  later frames start from.
- Browser tests (`js/e2e/editor.spec.ts`) frame the example as a page's
  element in Chromium and Firefox (and WebKit in CI): the file is read
  and saved through the host; the document, selection and undo history
  survive patches of the element's props and of a sibling in the same
  frame, never loaded again; a new theme reaches it; its chunks and worker
  load with no policy violation. `npm run test:browser` builds the example
  and checks its manifest first.

Migrating a host:

- Send a new theme or language to framed elements with
  `elements.update(...)` on what `framedElements` answers.
- A repository-type plugin's UI looks like the example: see its README
  for what a host does at its point.

## v0.2.0

### Roles are the host's

- `plugmanifest.Roles` is how a host reads a permission's default:
  `Order`, the roles it grants, lowest first, and `As`, other names it
  takes, each mapped to one of its roles or to "" for none. prx gives role
  names no meaning.
- `plugmanifest.Read(kind, extra, roles)` refuses a default the host
  doesn't take. The zero `Roles` refuses every default.
- `Roles.Holds(role, permission)` says whether a role holds a permission
  by default; `Roles.Role(name)` is the host's role a default names.
- `plugmanifest.Extensions` and `Permission.Check` check a default's form
  alone: lower-case words joined by dashes.
- Breaking: `plugmanifest.Roles` was a fixed list of shipped roles
  (`display`, `viewer`, `developer`, `operator`, `maintainer`, `admin`).

Migrating a host:

- Pass your roles to `plugmanifest.Read(kind, extra, roles)`, `Order`
  lowest first.
- Map each name you take that isn't a role of yours in `As`: a host
  without a wall-board token maps `display` to "" (held by no one), or to
  its own board token's role.
- If you checked a permission's default against the old list, use
  `roles.Holds` with your own.

### Pages declare their props

- `PageDef.Takes(props...)` declares the props a page takes from its
  mounts. describe lists them on the page and on each of its mounts
  (`props`), and says the contract's version (`protocol`, `prx.Protocol`,
  2).
- The runtime refuses a call that carries a prop its page doesn't take
  (`prx.ErrProp`): `ui`, `notify`, `source`, `read` and `ui.shows` on the
  server, `start` and `props` in the worker. A page that declares none
  takes none.
- `plugin.KitPage.Props` moves a kit's page to new props.
- hosttest: `Host.Open` takes the props the mount's point knows, and
  `Page.Props` moves an open page to new ones. Two new checks: a page gets
  the props it takes and no other, and new props draw the page anew. The
  reference plugin has a new page, `record`, which takes `item` and mounts
  at `record.tab`.

Migrating a plugin:

- Add `.Takes(...)` to each page that reads `c.Prop` or `c.Props`, or
  whose `Shows` question reads its props. Without it the page gets no
  props.

Migrating a host:

- Pass a page only the props describe lists for it, and drop the rest.
  A host that forwards every prop it knows gets `prx.ErrProp`.
- Refuse a plugin whose describe has a `ui` object without `ui.protocol`,
  or with one below 2: its pages declare no props, so they can't be told
  apart from pages that take none. Refuse one above your `prx.Protocol`
  too: its contract is a newer prx's. A plugin with no `ui` object (one
  with no pages) is no prx UI, and this doesn't apply to it.
- List your mount points and the props each passes in your plugin docs,
  following the convention in docs/hosting.md.
- hosttest: add the `props` argument to `Open`, implement `Page.Props`,
  and accept the reference plugin's `record.tab` mount.

### The embedded elements' module is a file of the release

- `plugin.Module(path)` names the script that defines a plugin's own
  elements (`prx.Embed`), and describe says it as `ui.module`: a path
  inside the release, relative, with no `.` or `..` element, ending in
  `.js` or `.mjs`.
- Breaking: `ui.module` was a script's source, passed through
  `plugin.Describe`'s `ui` object. A `ui` object that carries `module` is
  now refused (`prx.ErrModule`).
- `prx.CheckModulePath(path)` checks a path's form; `prx.CheckModule(release,
  path)` also checks it is a regular file of the release reached through
  no symbolic link.
- hosttest: `Host.Module(tb, path)` fetches what the host serves the
  sandboxed frame. The new check wants the release's bytes as
  `text/javascript` at `ui.module`, and nothing at any other path. The
  reference plugin's release files are `hosttest.Release()`.

Migrating a plugin:

- Move the module's source into a file the release ships (`files`,
  `include` or `assets` in the manifest), bundled into one script, and
  name it with `plugin.Module("web/elements.js")`.

Migrating a host:

- At install, check `ui.module` with `prx.CheckModule` against the
  unpacked, checksum-verified release, and refuse the plugin when it
  fails.
- Serve that file alone from the pinned release, as `text/javascript`
  with `nosniff`, into a sandboxed frame whose policy admits that script
  and no inline script. Stop serving `ui.module` as inline source.
- hosttest: install `hosttest.Release()` with the reference plugin and
  implement `Host.Module`.

### The browser client

- New: `@sideways-works/prx`, in `js/`, published to GitHub Packages at
  each `v<version>` tag. It imports no UI library:
  - `PageClient`: the page socket (first render, patches, events, new
    props, reconnecting) and the worker's takeover with its fallback;
  - `apply`, `firstDifference`, `find`, `local`, `drawsNothing`;
  - `pluginWorker` and `worker.js`, which defines `prxPush` and
    `prxReady` and calls `prxPlugin.call`;
  - `mount` and `setAdapter`: a renderer that draws each element kind
    through an adapter (`{components, tokens, theme}`), plain HTML where
    the adapter has none;
  - `text`, `messages`: words from a value and the plugin's locale files.
- `ci/pipeline.yml` checks `js/` and publishes it on a tag.

Migrating a host:

- Replace your own socket client, patch applier and worker bootstrap with
  the package's. Serve `worker.js` from your origin under the policy in
  docs/hosting.md, and the routes in `js/README.md` under each page's
  address.
- The worker's globals are `prxPush`, `prxReady` and `prxPlugin`, as the
  Go side has always named them.
- Draw through an adapter: `initPrx` from `@sideways-works/sideways-ui`,
  or your own.
- Pipeline owner: set the pipeline again with the `npm_write_token` var.
