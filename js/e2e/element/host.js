// The host's page: it mounts the plugin's own element framed on the UI's
// origin with framedElements, and lets the test change its props.
import { framedElements } from "/dist/bridge/index.js";

const params = new URLSearchParams(location.search);
const elements = framedElements({
  src: `${params.get("ui")}/e2e/element/frame.html`,
  handlers: { call: async () => null, navigate: () => {} },
  context: {
    plugin: "acme-lines",
    point: "file.panel",
    props: {},
    caller: { name: "Ada", role: "developer" },
    lang: "en",
    dir: "ltr",
    theme: "light",
    tokens: {},
  },
});
const mounted = elements("acme-lines", { lines: Number(params.get("lines") ?? 1) }, () => {});
document.body.append(mounted.el);
window.lines = (n) => mounted.set({ lines: n });
