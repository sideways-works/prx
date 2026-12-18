// The renderer: it draws a page's tree into the DOM through an adapter,
// which maps each element kind to a component of the host's look. prx
// itself draws nothing of its own but plain, unstyled HTML for the kinds
// an adapter leaves out. A patch redraws only the elements it changed: an
// element whose node, cells and pending state are the same keeps its DOM.
import type { PageClient, PageState } from "./client.js";
import { plain } from "./plain.js";
import type { Kind, Node, Value } from "./wire.js";
import { messages, raw, type Translate, text } from "./words.js";

// DrawContext is what a component draws with.
export type DrawContext = {
  state: PageState;
  lang: string;
  text: (v: Value | undefined) => string;
  raw: (v: Value | undefined) => unknown;
  // children are the node's children, drawn
  children: (n: Node) => HTMLElement[];
  // draw draws any node, such as a child the component lays out itself
  draw: (n: Node) => HTMLElement;
  // send, press and choose send what an element does (PageClient's)
  send: PageClient["send"];
  press: PageClient["press"];
  choose: PageClient["choose"];
};

// Draw draws one element.
export type Draw = (n: Node, ctx: DrawContext) => HTMLElement;

// Adapter is a look: a component for each element kind it draws, the
// design tokens it sets as CSS custom properties on the page's root, and
// its theme, set as the root's data-theme.
export type Adapter = {
  components: Partial<Record<Kind, Draw>>;
  tokens?: Record<string, string>;
  theme?: "light" | "dark" | "auto";
};

let current: Adapter | undefined;

// setAdapter makes a the look every page mounted after it draws with, and
// answers it.
export function setAdapter(a: Adapter): Adapter {
  current = a;
  return a;
}

// adapter is the look set with setAdapter, if any.
export const adapter = (): Adapter | undefined => current;

export type MountOptions = {
  adapter?: Adapter;
  lang: string;
  // translate looks up the plugin's words; by default the words the page
  // rendered with
  translate?: Translate;
};

// reads says whether a node's subtree shows a cell, so new cells redraw it.
const readsMemo = new WeakMap<Node, boolean>();
function reads(n: Node): boolean {
  let r = readsMemo.get(n);
  if (r === undefined) {
    r = JSON.stringify(n.p ?? {}).includes('"cell"') || (n.c ?? []).some(reads);
    readsMemo.set(n, r);
  }
  return r;
}

// controls answer at once, so a new address never marks them busy.
const controls = new Set<string>([
  "tabs",
  "filters",
  "form",
  "field",
  "select",
  "checkbox",
  "check",
  "segments",
  "radios",
]);

// holdsControls says whether a node is a control or holds one: a new
// address marks busy only what holds none.
const holding = new WeakMap<Node, boolean>();
function holdsControls(n: Node): boolean {
  let r = holding.get(n);
  if (r === undefined) {
    r = controls.has(n.t) || (n.c ?? []).some(holdsControls);
    holding.set(n, r);
  }
  return r;
}

const under = (key: string, k: string) => key === k || key.startsWith(`${k}/`);

// mount draws client's page into root, and keeps it drawn as it changes;
// it answers its undoing.
export function mount(root: HTMLElement, client: PageClient, opts: MountOptions): () => void {
  const look = opts.adapter ?? current;
  if (look?.theme) root.dataset.theme = look.theme;
  for (const [name, value] of Object.entries(look?.tokens ?? {}))
    root.style.setProperty(name.startsWith("--") ? name : `--${name}`, value);

  let drawn = new WeakMap<Node, HTMLElement>();
  let last: PageState | undefined;
  let words: { from?: Record<string, unknown>; t: Translate } = { t: (k) => k };

  const paint = (s: PageState) => {
    if (!s.tree) return;
    if (!opts.translate && words.from !== s.messages)
      words = { from: s.messages, t: messages(s.messages ?? {}, opts.lang) };
    const translate = opts.translate ?? words.t;
    // what changed since the last paint decides what is drawn anew
    const prev = last;
    const cellsChanged = !prev || prev.cells !== s.cells;
    const changedKeys = new Set<string>();
    if (prev) {
      for (const m of [prev.pressed, s.pressed, prev.chosen, s.chosen])
        for (const k of Object.keys(m)) changedKeys.add(k);
      for (const k of [...changedKeys])
        if (prev.pressed[k] === s.pressed[k] && prev.chosen[k]?.value === s.chosen[k]?.value)
          changedKeys.delete(k);
    }
    if (!prev || words.from !== prev.messages) drawn = new WeakMap();
    last = s;

    const ctx: DrawContext = {
      state: s,
      lang: opts.lang,
      text: (v) => text(v, s.cells, translate, opts.lang),
      raw: (v) => raw(v, s.cells),
      children: (n) => (n.c ?? []).map(draw),
      draw: (n) => draw(n),
      send: client.send.bind(client),
      press: client.press.bind(client),
      choose: client.choose.bind(client),
    };

    // busy marks content whose answer is on its way, and while a new
    // address renders all but the controls, which keep their DOM, focus
    // and caret
    function busy(el: HTMLElement, n: Node) {
      if (n.p?.busy || (s.stale && !holdsControls(n))) el.setAttribute("aria-busy", "true");
      else el.removeAttribute("aria-busy");
    }

    function draw(n: Node): HTMLElement {
      const had = drawn.get(n);
      const touched = [...changedKeys].some((k) => under(k, n.k));
      if (had && !touched && !(cellsChanged && reads(n))) {
        busy(had, n);
        for (const c of n.c ?? []) draw(c);
        return had;
      }
      const f = look?.components[n.t] ?? plain[n.t];
      // a kind this client doesn't know draws as nothing
      const el = f ? f(n, ctx) : document.createElement("span");
      el.dataset.prxKey = n.k;
      busy(el, n);
      drawn.set(n, el);
      return el;
    }

    const top = draw(s.tree);
    if (root.firstElementChild !== top || root.childElementCount !== 1) root.replaceChildren(top);
  };

  paint(client.state);
  const undo = client.subscribe(paint);
  return () => {
    undo();
    root.replaceChildren();
  };
}
