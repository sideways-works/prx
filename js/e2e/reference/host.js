// The host's page: it mounts the reference plugin's card framed on the
// UI's origin, as a host mounts it once it installed the plugin, and
// records the events the card sends.
import { framedElements } from "/dist/bridge/index.js";

const params = new URLSearchParams(location.search);
const seen = { events: [] };
window.seen = seen;

const elements = framedElements({
  src: `${params.get("ui")}/reference/`,
  handlers: { call: async () => null, navigate: () => {} },
  context: {
    plugin: "prx-conformance",
    props: {},
    caller: { name: "Ada", role: "developer" },
    lang: "en",
    dir: "ltr",
    theme: "light",
    tokens: {},
  },
});
const card = elements("prx-conformance-card", { title: "Count", count: 2 }, (name, value) =>
  seen.events.push([name, value]),
);
document.body.append(card.el);
window.count = (n) => card.set({ count: n });
