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

// Mounted is one of the plugin's own elements as the host mounted it: the
// DOM node the page holds (the element itself, or a frame it runs in),
// how to set new props on the same instance, and how to take it down.
export type Mounted = {
  el: HTMLElement;
  set(fields: Record<string, unknown>): void;
  close(): void;
};

// Elements mounts the plugin's own element tag with its props, fields;
// send carries its events up, each a name and a value. inPage mounts it
// in the page, for a plugin the host trusts; @sideways-works/prx/bridge's
// framedElements, in a sandboxed frame.
export type Elements = (
  tag: string,
  fields: Record<string, unknown>,
  send: (name: string, value: unknown) => void,
) => Mounted;

// inPage mounts the element in the page itself: a trusted plugin's alone.
// Its props are set as properties, and its prx-event events, whose detail
// is {name, value}, go up.
export const inPage: Elements = (tag, fields, send) => {
  const el = document.createElement(tag);
  Object.assign(el, fields);
  el.addEventListener("prx-event", (e) => {
    const d = (e as CustomEvent<{ name?: unknown; value?: unknown }>).detail;
    if (d && typeof d.name === "string") send(d.name, d.value);
  });
  return { el, set: (f) => Object.assign(el, f), close: () => {} };
};

export type MountOptions = {
  adapter?: Adapter;
  // elements mounts the plugin's own elements; without it each stands as
  // its label
  elements?: Elements;
  lang: string;
  // translate looks up the plugin's words; by default the words the page
  // rendered with
  translate?: Translate;
};

// own is a node's props as its drawing reads them: a plugin's own
// element's fields are set on it, never drawn.
const own = (n: Node) => (n.t === "element" ? { ...n.p, fields: undefined } : (n.p ?? {}));

// reads says whether a node's subtree shows a cell, so new cells redraw it.
const readsMemo = new WeakMap<Node, boolean>();
function reads(n: Node): boolean {
  let r = readsMemo.get(n);
  if (r === undefined) {
    r = JSON.stringify(own(n)).includes('"cell"') || (n.c ?? []).some(reads);
    readsMemo.set(n, r);
  }
  return r;
}

// shape is a subtree as it draws, the elements' fields left out: two
// trees of one shape differ in those fields alone, which are set on the
// same elements without drawing anything anew.
const shapeMemo = new WeakMap<Node, string>();
function shape(n: Node): string {
  let s = shapeMemo.get(n);
  if (s === undefined) {
    s = JSON.stringify([n.k, n.t, own(n), (n.c ?? []).map(shape)]);
    shapeMemo.set(n, s);
  }
  return s;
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

// boxes lay their children out and draw nothing from them: one whose own
// props and children's keys stay keeps its DOM, and only a child drawn
// anew takes its old one's place. So a plugin's element (a frame, which
// would load again if moved) stays where it is when a sibling changes.
const boxes = new Set<string>([
  "stack",
  "row",
  "grid",
  "section",
  "panel",
  "split",
  "card",
  "list",
  "item",
  "callout",
  "para",
]);

// flat is a node as a box draws it: its own props and its children's keys.
const flat = (n: Node) => JSON.stringify([n.k, n.t, own(n), (n.c ?? []).map((c) => c.k)]);

const under = (key: string, k: string) => key === k || key.startsWith(`${k}/`);

// mount draws client's page into root, and keeps it drawn as it changes;
// it answers its undoing.
export function mount(root: HTMLElement, client: PageClient, opts: MountOptions): () => void {
  const look = opts.adapter ?? current;
  if (look?.theme) root.dataset.theme = look.theme;
  for (const [name, value] of Object.entries(look?.tokens ?? {}))
    root.style.setProperty(name.startsWith("--") ? name : `--${name}`, value);

  let drawn = new WeakMap<Node, HTMLElement>();
  // byKey keeps each key's last drawing with its shape, so a tree whose
  // elements' fields alone changed keeps its DOM
  let byKey = new Map<
    string,
    { shape: string; flat: string; el: HTMLElement; kids?: HTMLElement[] }
  >();
  // live are the plugin's own elements, by key: one instance each for as
  // long as its key and tag stay, whatever else draws anew
  const live = new Map<
    string,
    { tag: string; node: Node; mounted: Mounted; last: Record<string, string> }
  >();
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
    if (!prev || words.from !== prev.messages) {
      drawn = new WeakMap();
      byKey = new Map();
    }
    last = s;
    const alive = new Set<string>();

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

    // element mounts the plugin's own element once for its key and sets
    // the props that changed on it: prx never draws inside it
    function element(n: Node): HTMLElement {
      const tag = n.p?.name ?? "";
      const fields: Record<string, unknown> = {};
      const sig: Record<string, string> = {};
      for (const [name, v] of Object.entries(n.p?.fields ?? {})) {
        fields[name] = v.key ? ctx.text(v) : ctx.raw(v);
        sig[name] = JSON.stringify(fields[name]) ?? "";
      }
      let e = live.get(n.k);
      if (e && e.tag !== tag) {
        e.mounted.close();
        live.delete(n.k);
        e = undefined;
      }
      if (!e) {
        const key = n.k;
        const send = (name: string, value: unknown) => {
          const on = live.get(key)?.node.p?.on;
          if (on) client.send(key, on, JSON.stringify(value ?? null), { event: name });
        };
        const mounted = opts.elements
          ? opts.elements(tag, fields, send)
          : { el: plain.element(n, ctx), set: () => {}, close: () => {} };
        e = { tag, node: n, mounted, last: sig };
        live.set(n.k, e);
      } else {
        const changed: Record<string, unknown> = {};
        for (const name of Object.keys(sig))
          if (sig[name] !== e.last[name]) changed[name] = fields[name];
        for (const name of Object.keys(e.last)) if (!(name in sig)) changed[name] = undefined;
        e.node = n;
        e.last = sig;
        if (Object.keys(changed).length > 0) e.mounted.set(changed);
      }
      alive.add(n.k);
      e.mounted.el.dataset.prxKey = n.k;
      return e.mounted.el;
    }

    function draw(n: Node): HTMLElement {
      if (n.t === "element") return element(n);
      const same = byKey.get(n.k);
      const had = drawn.get(n) ?? (same && same.shape === shape(n) ? same.el : undefined);
      const touched = [...changedKeys].some((k) => under(k, n.k));
      if (had && !touched && !(cellsChanged && reads(n))) {
        drawn.set(n, had);
        busy(had, n);
        for (const c of n.c ?? []) draw(c);
        return had;
      }
      const ownCells = JSON.stringify(own(n)).includes('"cell"');
      if (
        same?.kids &&
        boxes.has(n.t) &&
        same.flat === flat(n) &&
        !changedKeys.has(n.k) &&
        !(cellsChanged && ownCells)
      ) {
        const prior = same.kids;
        const kids = (n.c ?? []).map((c, i) => {
          const el = draw(c);
          const old = prior[i];
          if (old && old !== el) old.replaceWith(el);
          return el;
        });
        busy(same.el, n);
        drawn.set(n, same.el);
        byKey.set(n.k, { shape: shape(n), flat: same.flat, el: same.el, kids });
        return same.el;
      }
      const f = look?.components[n.t] ?? plain[n.t];
      // a kind this client doesn't know draws as nothing
      const el = f ? f(n, ctx) : document.createElement("span");
      el.dataset.prxKey = n.k;
      busy(el, n);
      drawn.set(n, el);
      const kids = (n.c ?? []).map((c) => drawn.get(c) ?? live.get(c.k)?.mounted.el);
      byKey.set(n.k, {
        shape: shape(n),
        flat: flat(n),
        el,
        kids: kids.every((k) => k !== undefined) ? (kids as HTMLElement[]) : undefined,
      });
      return el;
    }

    const top = draw(s.tree);
    if (root.firstElementChild !== top || root.childElementCount !== 1) root.replaceChildren(top);
    for (const [k, e] of live)
      if (!alive.has(k)) {
        e.mounted.close();
        live.delete(k);
      }
  };

  paint(client.state);
  const undo = client.subscribe(paint);
  return () => {
    undo();
    for (const e of live.values()) e.mounted.close();
    live.clear();
    root.replaceChildren();
  };
}
