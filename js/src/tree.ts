import type { Cells, Node, Op } from "./wire.js";

// under says whether key is k or inside it.
const under = (key: string, k: string) => key === k || key.startsWith(`${k}/`);

// at answers the tree with the element at key changed by f. The elements
// not on the way keep their identity, so a renderer redraws only what
// changed.
function at(n: Node, key: string, f: (n: Node) => Node): Node {
  if (n.k === key) return f(n);
  const c = n.c;
  if (!c) return n;
  const i = c.findIndex((x) => under(key, x.k));
  const kid = c[i];
  if (!kid) return n;
  const next = at(kid, key, f);
  if (next === kid) return n;
  const copy = c.slice();
  copy[i] = next;
  return { ...n, c: copy };
}

// apply applies a patch's ops in order. Cells it doesn't touch, and
// elements off the patched paths, stay the same objects.
export function apply(tree: Node, cells: Cells, ops: Op[]): { tree: Node; cells: Cells } {
  let t = tree;
  let cs = cells;
  for (const o of ops) {
    if (o.op === "cell" && o.id) {
      cs = { ...cs };
      if (o.v === undefined) delete cs[o.id];
      else cs[o.id] = o.v;
    } else if (o.op === "replace" && o.key && o.node) {
      const node = o.node;
      t = at(t, o.key, () => node);
    } else if (o.op === "children" && o.key) {
      const order = o.order ?? [];
      const added = new Map((o.add ?? []).map((n) => [n.k, n]));
      t = at(t, o.key, (n) => {
        const had = new Map((n.c ?? []).map((x) => [x.k, x]));
        return {
          ...n,
          c: order.map((k) => had.get(k) ?? added.get(k)).filter((x): x is Node => !!x),
        };
      });
    }
  }
  return { tree: t, cells: cs };
}

// local is a key's own part, as the plugin gave it.
export const local = (key: string) => key.slice(key.lastIndexOf("/") + 1);

// find is the element whose full key is key, or whose own key is.
export function find(n: Node, key: string): Node | undefined {
  if (n.k === key || n.k.endsWith(`/${key}`)) return n;
  for (const c of n.c ?? []) {
    const f = find(c, key);
    if (f) return f;
  }
  return undefined;
}

// drawsNothing says a page has nothing to show: its root is an empty
// stack, as prx.None renders. Its mount then draws no frame.
export const drawsNothing = (n: Node) => n.t === "stack" && !n.c?.length;

// firstDifference is where two trees first differ, or undefined when they
// are the same: a path of element kinds and child positions, since keys
// and words may come from data. A child the second lacks is missing, one
// it adds extra.
export function firstDifference(
  a: Node | undefined,
  b: Node | undefined,
  path = "",
): string | undefined {
  const here = `${path}${path ? ">" : ""}${b?.t ?? a?.t ?? "?"}`;
  if (!a || !b) return `${here} (${b ? "extra" : "missing"})`;
  if (a.t !== b.t) return `${path}${path ? ">" : ""}${a.t}|${b.t} (type)`;
  if (a.k !== b.k) return `${here} (key)`;
  if (JSON.stringify(a.p ?? {}) !== JSON.stringify(b.p ?? {})) return `${here} (props)`;
  const ac = a.c ?? [];
  const bc = b.c ?? [];
  for (let i = 0; i < Math.max(ac.length, bc.length); i++) {
    const d = firstDifference(ac[i], bc[i], `${here}[${i}]`);
    if (d) return d;
  }
  return undefined;
}
