import { describe, expect, it } from "vitest";
import { apply, drawsNothing, find, firstDifference, local } from "../src/tree.js";
import type { Node } from "../src/wire.js";

const tree: Node = {
  k: "root",
  t: "stack",
  c: [
    { k: "root/title", t: "heading", p: { text: { v: "Builds" } } },
    {
      k: "root/list",
      t: "list",
      c: [
        { k: "root/list/a", t: "item" },
        { k: "root/list/b", t: "item" },
      ],
    },
  ],
};

describe("apply", () => {
  it("sets and removes cells, keeping the others", () => {
    const { cells } = apply(tree, { a: 1, b: 2 }, [
      { op: "cell", id: "a", v: 3 },
      { op: "cell", id: "b" },
    ]);
    expect(cells).toEqual({ a: 3 });
  });

  it("replaces an element and keeps the elements off its path", () => {
    const node: Node = { k: "root/list/b", t: "item", p: { text: { v: "new" } } };
    const out = apply(tree, {}, [{ op: "replace", key: "root/list/b", node }]);
    expect(out.tree).not.toBe(tree);
    expect(out.tree.c?.[0]).toBe(tree.c?.[0]);
    expect(out.tree.c?.[1]?.c?.[0]).toBe(tree.c?.[1]?.c?.[0]);
    expect(out.tree.c?.[1]?.c?.[1]).toBe(node);
  });

  it("reorders children, adds new ones and drops the rest", () => {
    const c: Node = { k: "root/list/c", t: "item" };
    const out = apply(tree, {}, [
      { op: "children", key: "root/list", order: ["root/list/c", "root/list/a"], add: [c] },
    ]);
    expect(out.tree.c?.[1]?.c?.map((n) => n.k)).toEqual(["root/list/c", "root/list/a"]);
    expect(out.tree.c?.[1]?.c?.[1]).toBe(tree.c?.[1]?.c?.[0]);
  });

  it("leaves the tree as it was for a key it lacks", () => {
    expect(apply(tree, {}, [{ op: "replace", key: "elsewhere", node: tree }]).tree).toBe(tree);
  });
});

describe("the tree's helpers", () => {
  it("finds by full or own key", () => {
    expect(find(tree, "b")?.k).toBe("root/list/b");
    expect(find(tree, "root/title")?.t).toBe("heading");
    expect(find(tree, "none")).toBeUndefined();
    expect(local("root/list/b")).toBe("b");
  });

  it("tells an empty page", () => {
    expect(drawsNothing({ k: "root", t: "stack" })).toBe(true);
    expect(drawsNothing(tree)).toBe(false);
  });

  it("says where two trees first differ", () => {
    expect(firstDifference(tree, tree)).toBeUndefined();
    const other = apply(tree, {}, [
      { op: "replace", key: "root/title", node: { k: "root/title", t: "text" } },
    ]).tree;
    expect(firstDifference(tree, other)).toBe("stack[0]>heading|text (type)");
    const fewer = apply(tree, {}, [{ op: "children", key: "root/list", order: ["root/list/a"] }]);
    expect(firstDifference(tree, fewer.tree)).toBe("stack[1]>list[1]>item (missing)");
  });
});
