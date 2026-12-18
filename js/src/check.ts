// What the page takes from a plugin's worker, checked as the host checks
// a tree before it keeps it (prx.Validate): known kinds, a key on every
// element, and links to the host's own paths or to https. The worker runs
// the plugin's own code, so its patches are no more trusted than its
// server's.
import { kinds, type Node, type Op } from "./wire.js";

const known = new Set<string>(kinds);

// safeHref says whether an address may be a link's: a path in the host
// (not another host's, //…) or an https address.
export function safeHref(h: string): boolean {
  if (/[\\\0\r\n\t ]/.test(h)) return false;
  return (h.startsWith("/") && !h.startsWith("//")) || h.startsWith("https://");
}

// refusal says what is wrong with a node and its children, or undefined.
export function refusal(n: Node, depth = 0): string | undefined {
  if (depth > 64) return "nested too deep";
  if (!known.has(n.t)) return `no element ${JSON.stringify(n.t)}`;
  if (!n.k) return "an element without a key";
  if (n.p?.href && !safeHref(n.p.href)) return `link ${JSON.stringify(n.p.href)}`;
  for (const c of n.c ?? []) {
    const why = refusal(c, depth + 1);
    if (why) return why;
  }
  return undefined;
}

// opsRefusal says what is wrong with a patch's new elements, or undefined.
export function opsRefusal(ops: Op[]): string | undefined {
  for (const o of ops) {
    for (const n of [...(o.node ? [o.node] : []), ...(o.add ?? [])]) {
      const why = refusal(n);
      if (why) return why;
    }
  }
  return undefined;
}
