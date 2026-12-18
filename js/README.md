# @sideways-works/prx

prx's browser client. A host uses it to draw a plugin's pages:

- the page socket (`PageClient`): the first render, patches over a
  WebSocket, events, new props, and reconnecting;
- the tree and its patches (`apply`, `firstDifference`);
- the plugin's WebAssembly worker (`pluginWorker`, and `worker.js`, which
  defines `prxPush` and `prxReady` and calls `prxPlugin.call`);
- a renderer (`mount`) that draws through an adapter: a component for each
  element kind, design tokens and a theme.

It draws nothing of its own but plain HTML for the kinds an adapter leaves
out, and imports no UI library. `@sideways-works/sideways-ui`'s `initPrx`
is one adapter.

## Install it

The package is private on GitHub Packages, as `@sideways-works/sideways-ui`
is. With the same `.npmrc`:

```sh
npm install @sideways-works/prx@0.2.0 --save-exact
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

## Develop

```sh
npm ci
npm run lint
npm test
npm run build
```
