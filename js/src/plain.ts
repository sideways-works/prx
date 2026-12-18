// Plain HTML for every element kind, unstyled: what a page draws as when
// its adapter leaves a kind out. Each is the closest semantic element,
// with the element's words, its children and its events.
import { safeHref } from "./check.js";
import type { Draw, DrawContext } from "./render.js";
import type { Kind, Node } from "./wire.js";

type Attrs = Record<string, string | boolean | undefined>;

// h makes an element with attributes and children.
export function h(tag: string, attrs: Attrs = {}, ...kids: (Node | HTMLElement | string)[]) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === true) el.setAttribute(k, "");
    else if (typeof v === "string") el.setAttribute(k, v);
  }
  for (const k of kids) if (typeof k === "string" || k instanceof HTMLElement) el.append(k);
  return el;
}

// href is an address a link may have, or none.
export const href = (h: string | undefined) => (h && safeHref(h) ? h : undefined);

// box is a container of a tag holding the element's words, if any, and
// its children.
const box =
  (tag: string, words?: string): Draw =>
  (n, ctx) => {
    const el = h(tag, { "data-prx": n.t });
    const t = ctx.text(n.p?.text);
    if (t) el.append(h(words ?? "span", {}, t));
    el.append(...ctx.children(n));
    return el;
  };

// words is an element of a tag showing the element's words alone.
const words =
  (tag: string): Draw =>
  (n, ctx) =>
    h(tag, { "data-prx": n.t }, ctx.text(n.p?.text));

// act sends a node's action, marking it pending until its reply.
const act = (n: Node, ctx: DrawContext, value?: string) => {
  if (n.p?.on) ctx.press(n.k, n.p.on, value ?? n.p.arg);
};

const link: Draw = (n, ctx) => {
  const a = h("a", { href: href(n.p?.href), "aria-current": n.p?.current ? "page" : undefined });
  a.append(ctx.text(n.p?.text), ...ctx.children(n));
  return a;
};

const button: Draw = (n, ctx) => {
  const b = h("button", {
    type: "button",
    disabled: !!n.p?.disabled || ctx.state.pressed[n.k] !== undefined,
    "data-tone": n.p?.tone,
  });
  b.append(ctx.text(n.p?.text));
  b.addEventListener("click", () => act(n, ctx));
  return b;
};

// formValues are a form's controls' values by name, a checkbox as true or
// false.
function formValues(form: HTMLFormElement): Record<string, string> {
  const out: Record<string, string> = {};
  for (const el of Array.from(form.elements)) {
    const c = el as HTMLInputElement;
    if (!c.name) continue;
    if (c.type === "checkbox") out[c.name] = String(c.checked);
    else if (c.type === "radio") {
      if (c.checked) out[c.name] = c.value;
    } else out[c.name] = c.value;
  }
  return out;
}

const form: Draw = (n, ctx) => {
  const f = h("form", { "data-prx": n.t }) as HTMLFormElement;
  f.append(...ctx.children(n));
  f.addEventListener("submit", (e) => {
    e.preventDefault();
    if (n.p?.on) ctx.press(n.k, n.p.on, undefined, formValues(f));
  });
  return f;
};

const field: Draw = (n, ctx) => {
  const id = `prx-${n.k}`;
  const input = h("input", {
    id,
    name: n.p?.name,
    type: n.p?.input || "text",
    required: !!n.p?.required,
    placeholder: ctx.text(n.p?.placeholder) || undefined,
  }) as HTMLInputElement;
  input.value = String(ctx.raw(n.p?.value) ?? "");
  return h("label", { for: id, "data-prx": n.t }, ctx.text(n.p?.text), input);
};

const select: Draw = (n, ctx) => {
  const s = h("select", { name: n.p?.name }) as HTMLSelectElement;
  for (const o of n.p?.options ?? []) s.append(h("option", { value: o.value }, ctx.text(o.label)));
  s.value = ctx.state.chosen[n.k]?.value ?? String(ctx.raw(n.p?.value) ?? "");
  if (n.p?.on) s.addEventListener("change", () => ctx.choose(n.k, n.p?.on ?? "", s.value));
  return h("label", { "data-prx": n.t }, ctx.text(n.p?.text), s);
};

const checkbox: Draw = (n, ctx) => {
  const c = h("input", { type: "checkbox", name: n.p?.name }) as HTMLInputElement;
  c.checked = ctx.raw(n.p?.value) === true || ctx.raw(n.p?.value) === "true";
  if (n.p?.on) c.addEventListener("change", () => act(n, ctx, String(c.checked)));
  return h("label", { "data-prx": n.t }, c, ctx.text(n.p?.text));
};

// choices draws radios or segments: one choice of the node's options.
const choices: Draw = (n, ctx) => {
  const now = ctx.state.chosen[n.k]?.value ?? String(ctx.raw(n.p?.value) ?? "");
  const set = h("fieldset", { "data-prx": n.t }, h("legend", {}, ctx.text(n.p?.text)));
  for (const o of n.p?.options ?? []) {
    const r = h("input", {
      type: "radio",
      name: n.p?.name ?? n.k,
      value: o.value,
    }) as HTMLInputElement;
    r.checked = o.value === now;
    if (n.p?.on) r.addEventListener("change", () => ctx.choose(n.k, n.p?.on ?? "", o.value));
    set.append(h("label", {}, r, ctx.text(o.label)));
  }
  return set;
};

const tabs: Draw = (n, ctx) => {
  const kids = n.c ?? [];
  const now = ctx.state.chosen[n.k]?.value ?? String(ctx.raw(n.p?.value) ?? "");
  const list = h("div", { role: "tablist" });
  const el = h("div", { "data-prx": n.t }, list);
  for (const t of kids) {
    const name = t.k.slice(t.k.lastIndexOf("/") + 1);
    const b = h("button", { type: "button", role: "tab", "aria-selected": String(name === now) });
    b.append(ctx.text(t.p?.text));
    if (n.p?.on) b.addEventListener("click", () => ctx.choose(n.k, n.p?.on ?? "", name));
    list.append(b);
    if (name === now) el.append(ctx.draw(t));
  }
  return el;
};

const table: Draw = (n, ctx) => {
  const head = h("tr");
  for (const c of n.p?.columns ?? []) head.append(h("th", { scope: "col" }, ctx.text(c)));
  for (const c of n.p?.heads ?? []) head.append(h("th", { scope: "col" }, ctx.text(c.label)));
  const body = h("tbody");
  body.append(...ctx.children(n));
  return h("table", { "data-prx": n.t }, h("thead", {}, head), body);
};

const row: Draw = (n, ctx) => {
  const tr = h("tr", { "data-prx": n.t });
  for (const c of ctx.children(n)) tr.append(h("td", {}, c));
  return tr;
};

const dialog: Draw = (n, ctx) => {
  const d = h("dialog", { "data-prx": n.t, open: ctx.raw(n.p?.value) !== false });
  d.append(h("h2", {}, ctx.text(n.p?.text)), ...ctx.children(n));
  if (n.p?.on) d.addEventListener("close", () => act(n, ctx));
  return d;
};

const heading: Draw = (n, ctx) => {
  const level = Math.min(Math.max(n.p?.level ?? 2, 2), 4);
  return h(`h${level}`, { "data-prx": n.t }, ctx.text(n.p?.text));
};

const status: Draw = (n, ctx) =>
  h("span", { "data-prx": n.t, "data-status": n.p?.status, role: "status" }, ctx.text(n.p?.text));

const image: Draw = (n, ctx) =>
  h("img", { src: href(n.p?.href), alt: ctx.text(n.p?.text), "data-prx": n.t });

const download: Draw = (n, ctx) =>
  h("a", { href: href(n.p?.href), download: true, "data-prx": n.t }, ctx.text(n.p?.text));

const meter: Draw = (n, ctx) => {
  const m = h("meter", { min: "0", max: String(n.p?.of ?? 1), value: String(n.p?.fill ?? 0) });
  return h("label", { "data-prx": n.t }, ctx.text(n.p?.text), m);
};

const copy: Draw = (n, ctx) => {
  const value = String(ctx.raw(n.p?.value) ?? "");
  const b = h("button", { type: "button", "data-prx": n.t }, ctx.text(n.p?.text));
  b.addEventListener("click", () => void navigator.clipboard?.writeText(value));
  return h("span", {}, h("code", {}, value), b);
};

// embed stands for the plugin's own element by its label: a host draws
// the element itself, in a sandboxed frame or in the page.
const embed: Draw = (n, ctx) =>
  h("figure", {
    "data-prx": n.t,
    "data-element": n.p?.name,
    role: "img",
    "aria-label": ctx.text(n.p?.text),
  });

// element stands for the plugin's own element by its label, where the host
// mounts none (MountOptions.elements).
const element: Draw = (n, ctx) =>
  h("figure", {
    "data-prx": n.t,
    "data-element": n.p?.name,
    role: "img",
    "aria-label": ctx.text(n.p?.text),
  });

const loading: Draw = (n, ctx) =>
  h("p", { "data-prx": n.t, role: "status", "aria-busy": "true" }, ctx.text(n.p?.text));

export const plain: Record<Kind, Draw> = {
  stack: box("div"),
  row: box("div"),
  grid: box("div"),
  section: box("section", "h2"),
  heading,
  text: words("span"),
  link,
  button,
  form,
  field,
  select,
  checkbox,
  table,
  "table-row": row,
  status,
  chart: box("figure", "figcaption"),
  empty: box("p"),
  loading,
  dialog,
  tabs,
  tab: box("div"),
  list: box("ul"),
  item: box("li"),
  image,
  download,
  logo: words("span"),
  shell: box("div", "h1"),
  sidenav: box("nav"),
  navgroup: box("div"),
  navitem: link,
  para: box("p"),
  tiles: box("div"),
  tile: box("div"),
  filters: form,
  segments: choices,
  data: table,
  "data-row": row,
  card: box("article"),
  check: checkbox,
  tag: words("span"),
  command: box("div"),
  copy,
  crumbs: box("nav"),
  header: box("header"),
  facts: box("dl"),
  fact: box("div", "dt"),
  markdown: box("div"),
  radios: choices,
  callout: box("aside"),
  panel: box("section", "h2"),
  split: box("div"),
  pills: box("nav"),
  glyph: words("span"),
  title: box("div", "h1"),
  name: link,
  chips: box("div"),
  skeleton: loading,
  spark: box("figure", "figcaption"),
  bars: box("figure", "figcaption"),
  bar: box("div"),
  embed,
  element,
  meter,
};
