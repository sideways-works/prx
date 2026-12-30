# @sideways-works/prx

prx's browser client. A host uses it to draw a plugin's pages:

- the page socket (`PageClient`): the first render, patches over a
  WebSocket, events, new props, and reconnecting;
- the tree and its patches (`apply`, `firstDifference`);
- the plugin's WebAssembly worker (`pluginWorker`, and `worker.js`, which
  defines `prxPush` and `prxReady` and calls `prxPlugin.call`);
- a renderer (`mount`) that draws through an adapter: a component for each
  element kind, design tokens and a theme;
- the bridge (`@sideways-works/prx/bridge`) between a plugin's own UI and
  the page that mounts it.

It draws nothing of its own but plain HTML for the kinds an adapter leaves
out, and imports no UI library. `@sideways-works/sideways-ui`'s `initPrx`
is one adapter.

## Install it

The package is private on GitHub Packages, as `@sideways-works/sideways-ui`
is. With the same `.npmrc`:

```sh
npm install @sideways-works/prx@0.5.2 --save-exact
```

## Use it

```ts
import { PageClient, mount, setAdapter } from "@sideways-works/prx";

setAdapter({ components: { button: myButton }, tokens: { ink: "#111" }, theme: "auto" });

const client = new PageClient({
  base: "/api/plugins/orders/pages/counter",
  page: "counter",
  props: { repo: "shop" },
  lang: "en",
  token: () => session.token,
  worker: { script: "/prx-worker.js" },
});
const unmount = mount(document.querySelector("#page")!, client, { lang: "en" });
```

The host serves:

- the page's address (`base`): `GET base?<props>&lang=<lang>` answers the
  first render, `POST base/events` takes a message as a request, and the
  WebSocket `base/live` is the page socket. Its first message is
  `{token, page, lang, props}`.
- `worker.js` from its own origin (here `/prx-worker.js`), with the policy
  `default-src 'none'; script-src 'self' 'wasm-unsafe-eval'`, and Go's
  `wasm_exec.js` beside each build (or at `worker.exec(wasm)`).

The host contract is in prx's `docs/hosting.md`.

## Transports

How the page reaches its host is its transport. `PageClient` keeps what it
draws (the tree, pending events, the worker); the transport opens the
page, says who the viewer is, and matches each answer to its event.
`requestFirst({base, token})`, above, is the default: the first render
from a request, a socket opened with the viewer's token, patches
numbered by `seq`. A host that knows the viewer by the browser's cookies uses
`socketFirst`:

```ts
import { PageClient, socketFirst } from "@sideways-works/prx";

const client = new PageClient({
  transport: socketFirst({
    // the address carries the props, encoded as the host reads them
    url: ({ props, lang }) =>
      `/api/v1/plugins/orders/pages/counter/live?${new URLSearchParams({ ...props, lang })}`,
    credentials: "cookie",
    // the browser hides why a host refused the upgrade: ask. Only a 401
    // says signed out; a 5xx or a network error can't tell, so the page
    // keeps opening again
    probe: async () => {
      const r = await fetch("/api/v1/user");
      return r.status === 401 ? "signed_out" : r.ok ? "gone" : undefined;
    },
  }),
  props: { repo: "shop" },
  lang: "en",
});
```

Its socket's first message is the render; events carry an `id` that the
answer echoes; a push is a `patch` with none; the plugin's refusal is a
`problem`, the host's a `refused` with a `code`; `{type: "error", code}`
ends the page. A render again from the page's cells goes as `{id, again:
true}`, and the host answers it as an event, with a `patch`.

Both transports number patches. The render's `seq` is the base (0 when a
socket-first render has none); each `patch`, and each `problem` with ops,
carries `seq` one past the last. One that skips a number, repeats one or
has none means a change was lost: the page drops the connection and opens
again, and the host renders it anew. A socket-first host numbers them
where its socket writes them, so pushes and answers go out in the order of
their numbers.

On a socket-first page, a close that doesn't end it opens the page again,
for as long as it takes; after a few closes before the host said anything, `probe` says
whether the host refused the upgrade (a code ends the page) or can't tell
(undefined, or a failure: it keeps trying). It carries events and renders
again alone: new props open the page again at the address `url` makes of
them, which must carry them, and no worker takes the page over.

Either transport renders the page again from the cells the host holds
every `again` milliseconds (four minutes unless set; 0 never), which
reads anew and refreshes signed links. `client.renderAgain()` asks at
once, as when the page shows again after a while hidden, and the next
one on its own comes a full `again` later. It answers the request's id,
or undefined while the page opens again (which renders it anew anyway)
or once it ended.

Both end a page the same way: `state.ended` is a `PageError`, `{code}`,
whether the host closed with 4401, 4403 or 4404, sent `{type: "error",
code}`, or refused the upgrade (`probe`). The codes are `signed_out`, `forbidden`, `gone`,
`invalid` and `failed` (any other); show them in the reader's language.
`state.refused` is the code of a refused event when the host gave one,
`state.reconnecting` says the page renders anew once its connection is
back, and `state.extra` holds the render's fields prx doesn't read.

A host with another handshake writes its own `Transport`: `open(sink,
{props, lang})` answers a `Connection` (`send`, `close`) and tells the
`sink` each `render`, `answer` (with the `event` it answers), `lost`
connection and `end`; `moves` says new props move the open page, and
`worker` that it carries a worker's cells and reads.

## The bridge

A plugin's own UI (its custom elements, an editor) runs in a sandboxed
frame on an origin of its own and reaches the page that mounts it through
`@sideways-works/prx/bridge`, a typed RPC over a MessagePort. Each request
has an id and a deadline and can be canceled. The UI never holds a
credential: the host makes its calls with the viewer's identity.

In the plugin's UI:

```ts
import { connect } from "@sideways-works/prx/bridge";

const host = connect(); // in a frame: the parent page, bridged
const ctx = await host.context(); // plugin, point, props, caller, lang, dir, theme, tokens
host.onContext((c) => applyTheme(c)); // a new theme or language, live
const file = await host.call("files/read", { path: ctx.props.path }, { deadline: 5000 });
const stop = host.subscribe("repo.push", (data) => reload(data));
await host.navigate("/repos/shop"); // a path in the app or an http(s) address
await host.toast("Saved", "success");
if (await host.confirm("Discard your changes?")) discard();
host.emit("dirty", true); // also height, shows and title
```

A host may offer named bridges, calls of its own beyond the plugin's
routes. Its handshake declares their names; a call of one it doesn't
offer rejects with code `"unoffered"` and never reaches the host:

```ts
if ((await host.bridges()).includes("notes")) {
  const note = await host.bridge("notes").call("read", { id: "welcome" });
}
await host.bridge("search").call("query", { text: "a" }).catch((e) => e.code); // "unoffered"
```

`frameWorker(url)` starts a worker from one of the bundle's scripts: a
sandboxed frame's origin is opaque, and the browser refuses a worker
started from an address there.

In the host's page:

```ts
import { serve } from "@sideways-works/prx/bridge";

const frame = document.createElement("iframe");
frame.sandbox = "allow-scripts";
frame.src = `${uiAddress}#prx-host=${encodeURIComponent(location.origin)}`;
const served = serve(
  {
    call: (route, body, signal) => fetchPluginRoute(plugin, route, body, signal), // your fetch and auth
    navigate: (href) => router.go(href),
    subscribe: (topic, push, signal) => feed.listen(topic, push, signal),
    toast: (message, tone) => toasts.show(message, tone),
    confirm: (message, signal) => dialogs.confirm(message, signal),
    emit: (name, value) => name === "height" && (frame.style.height = `${value}px`),
    // named bridges: your own calls, each checked against what the plugin
    // was granted and what the viewer may do, on every call
    bridges: { notes: (op, args, signal) => notesAPI(plugin, op, args, signal) },
  },
  context,
  { frame, origin: "null" }, // a sandboxed frame's messages come from origin "null"
);
document.body.append(frame);
served.update({ theme: "dark" }); // reaches the UI at once
```

A page's `element` node (`prx.Element`) is the plugin's own element. `mount`
mounts each once per key through `elements` and sets only its changed
props on that instance; prx never draws inside it. In an untrusted
plugin's case, the host mounts it framed:

```ts
import { framedElements } from "@sideways-works/prx/bridge";

const elements = framedElements({ src: `${uiOrigin}/${digest}/`, handlers, context });
mount(root, client, { lang: "en", elements });
elements.update({ theme: "dark", tokens }); // every frame, at once, none loaded again
```

and the bundle's entry, in the frame, makes it (`examples/editor` is a
whole plugin built this way):

```ts
import { connect, mountElement } from "@sideways-works/prx/bridge";

customElements.define("acme-editor", AcmeEditor);
if (window.parent !== window) await mountElement(connect());
```

The frame says hello to the origin its address names (`prx-host`); the
host answers only its own frame's window, from the origin it expects, with
a new port. Both sides check every request: a route relative to the
plugin's own, an address that is an app path or http(s), an emitted value
of the right kind, a bridge's call of a bridge the host offers. A host
that trusts a plugin mounts its UI in the page and gives it the same API
with `direct(handlers, context)` and `attach(element, host)`;
`connect(element)` finds it.

## Develop

```sh
npm ci
npm run lint
npm test
npm run build
npm run test:browser # Chromium, Firefox and WebKit, from npx playwright install
```

`test:browser` also builds the editor example (`examples/editor`) and
checks that its manifest lists the bundle it builds: its browser tests
frame it as a page's element under prx's frame policy.
