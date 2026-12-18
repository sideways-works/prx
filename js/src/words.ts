import type { Cells, Value } from "./wire.js";

// Translate looks a key up in the plugin's words, with its arguments.
export type Translate = (key: string, args: Record<string, unknown>) => string;

// raw is a value's own number, string or bool, before it is shown; a key
// has none.
export function raw(v: Value | undefined, cells: Cells): unknown {
  if (!v || v.key) return undefined;
  return v.cell !== undefined ? cells[v.cell] : v.v;
}

// show is a raw value as words, numbers in the page's language.
export function show(x: unknown, lang: string): string {
  if (typeof x === "number") return new Intl.NumberFormat(lang).format(x);
  if (typeof x === "string") return x;
  if (typeof x === "boolean") return String(x);
  return "";
}

// text resolves a value to words: a key through translate with its
// arguments, a cell's value or a plain value.
export function text(
  v: Value | undefined,
  cells: Cells,
  translate: Translate,
  lang: string,
): string {
  if (!v) return "";
  if (v.key) {
    const args: Record<string, unknown> = {};
    for (const [k, a] of Object.entries(v.args ?? {}))
      args[k] = raw(a, cells) ?? text(a, cells, translate, lang);
    return translate(v.key, args);
  }
  return show(raw(v, cells), lang);
}

// messages is a Translate over a plugin's words as describe ships them:
// nested objects of strings, {name} placeholders, and i18next's plural
// endings (_one, _other and the rest) chosen by a count argument.
export function messages(words: Record<string, unknown>, lang: string): Translate {
  const plural = new Intl.PluralRules(lang);
  const lookup = (key: string): unknown =>
    key
      .split(".")
      .reduce<unknown>((o, k) => (o as Record<string, unknown> | undefined)?.[k], words);
  return (key, args) => {
    let found = lookup(key);
    if (typeof args.count === "number") {
      const form = lookup(`${key}_${plural.select(args.count)}`) ?? lookup(`${key}_other`);
      if (typeof form === "string") found = form;
    }
    if (typeof found !== "string") return key;
    return found.replace(/\{\{?\s*(\w+)\s*\}?\}/g, (m, name: string) =>
      name in args ? show(args[name], lang) : m,
    );
  };
}
