// The host's page for the editor example: it draws a prx page whose tree
// holds the plugin's own element, the editor, through the browser client's
// mount with a page client of its own, and mounts the element framed on
// the bundle's origin. It answers the editor's files/read and files/write
// from a table, and records what reaches it.
import { framedElements } from "/dist/bridge/index.js";
import { apply, mount } from "/dist/index.js";

const params = new URLSearchParams(location.search);
const files = { "README.md": "# Shop\n\nA small shop.\n" };
const seen = { reads: [], writes: [], emits: [], events: [], refused: [], loads: 0 };
window.seen = seen;

const tokens = {
  light: { "--surface": "rgb(255, 255, 255)", "--ink": "rgb(17, 17, 17)" },
  dark: { "--surface": "rgb(22, 24, 28)", "--ink": "rgb(232, 232, 234)" },
};

const elements = framedElements({
  src: params.get("src"),
  handlers: {
    call: async (route, body) => {
      if (route === "files/read") {
        seen.reads.push(body.path);
        return { text: files[body.path] ?? "" };
      }
      if (route === "files/write") {
        seen.writes.push(body);
        files[body.path] = body.text;
        return {};
      }
      throw new Error(`no route ${route}`);
    },
    navigate: () => {},
    emit: (name, value) => seen.emits.push([name, value]),
    refused: (why) => seen.refused.push(why),
  },
  context: {
    plugin: "prx-editor",
    point: "file.editor",
    props: { repo: "shop", path: "README.md" },
    caller: { name: "Ada", role: "developer" },
    lang: "en",
    dir: "ltr",
    theme: "light",
    tokens: tokens.light,
  },
  label: () => "Editor",
});

// The page as the plugin draws it: the file's path above a box that holds
// the editor.
const editor = (fields) => ({
  k: "root/box/editor",
  t: "element",
  p: { name: "prx-editor-file", text: { v: "README.md" }, on: "@dirty", fields },
});
const tree = {
  k: "root",
  t: "stack",
  c: [
    { k: "root/title", t: "heading", p: { text: { v: "README.md" } } },
    {
      k: "root/box",
      t: "section",
      p: { text: { v: "Editor" } },
      c: [
        editor({
          repo: { v: "shop" },
          path: { v: "README.md" },
          readOnly: { v: false },
          fontSize: { v: 14 },
        }),
      ],
    },
  ],
};

// client is a page client of the test's own: its state moves with each
// patch the test applies, and what the page sends is recorded.
const listeners = new Set();
const client = {
  state: {
    tree,
    cells: {},
    note: "",
    failed: false,
    stale: false,
    going: false,
    local: false,
    pressed: {},
    chosen: {},
  },
  subscribe: (f) => {
    listeners.add(f);
    return () => listeners.delete(f);
  },
  send: (key, action, value, values) => seen.events.push({ key, action, value, values }),
  press: () => {},
  choose: () => {},
};

mount(document.getElementById("page"), client, { lang: "en", elements });

const frame = document.querySelector("iframe");
frame.addEventListener("load", () => seen.loads++);
window.firstFrame = frame;

// patch applies a patch of the page's tree, as the page socket does.
window.patch = (ops) => {
  const next = apply(client.state.tree, client.state.cells, ops);
  client.state = { ...client.state, tree: next.tree, cells: next.cells };
  for (const f of listeners) f(client.state);
};
window.theme = (t) => elements.update({ theme: t, tokens: tokens[t] });
