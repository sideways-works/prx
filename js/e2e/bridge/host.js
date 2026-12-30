// The host's page: it frames the plugin's UI on the UI's origin, sandboxed,
// and answers it through the bridge, recording what reaches it.
import { BridgeError, serve } from "/dist/bridge/index.js";

const params = new URLSearchParams(location.search);
const ui = params.get("ui");
const seen = { calls: [], navigated: [], emits: [], refused: [], aborted: [], bridged: [] };
window.seen = seen;

const frame = document.createElement("iframe");
frame.sandbox = "allow-scripts";
const named = params.get("named") ?? location.origin;
frame.src = `${ui}/e2e/bridge/frame.html?${params.get("frame") ?? ""}#prx-host=${encodeURIComponent(named)}`;

const context = {
  plugin: "acme-editor",
  point: "file.editor",
  props: { repo: "shop", path: "README.md" },
  caller: { name: "Ada", role: "developer" },
  lang: "en",
  dir: "ltr",
  theme: "light",
  tokens: { "--ink": "rgb(17, 17, 17)" },
};

window.served = serve(
  {
    call: (route, body, signal) => {
      seen.calls.push({ route, body });
      if (route === "slow")
        return new Promise((_, reject) =>
          signal.addEventListener("abort", () => {
            seen.aborted.push(route);
            reject(new Error("aborted"));
          }),
        );
      return Promise.resolve({ text: "# Shop", route });
    },
    navigate: (href) => seen.navigated.push(href),
    emit: (name, value) => {
      seen.emits.push([name, value]);
      if (name === "height") frame.style.height = `${value}px`;
    },
    refused: (why) => seen.refused.push(why),
    confirm: async () => true,
    // notes is a named bridge: read is answered, write refused as a host
    // refuses a call the viewer may not make
    bridges: {
      notes: async (op, args) => {
        seen.bridged.push(op);
        if (op === "write") throw new BridgeError("refused", "the viewer may not write notes");
        return { op, id: args?.id };
      },
    },
  },
  context,
  { frame, origin: params.get("origin") ?? "null" },
);
document.body.append(frame);
