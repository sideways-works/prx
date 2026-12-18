import { describe, expect, it, vi } from "vitest";
import type { PageClient, PageState } from "../src/client.js";
import { h } from "../src/plain.js";
import { type Adapter, mount, setAdapter } from "../src/render.js";
import { apply } from "../src/tree.js";
import type { Node } from "../src/wire.js";

const tree: Node = {
  k: "root",
  t: "stack",
  c: [
    { k: "root/title", t: "heading", p: { text: { key: "title" }, level: 2 } },
    { k: "root/n", t: "text", p: { text: { cell: "n" } } },
    { k: "root/add", t: "button", p: { text: { v: "Add" }, on: "@click" } },
  ],
};

// page is a client's state that a test moves by hand.
function page(state: Partial<PageState>) {
  const listeners = new Set<(s: PageState) => void>();
  const c = {
    state: {
      cells: {},
      note: "",
      failed: false,
      stale: false,
      going: false,
      local: false,
      pressed: {},
      chosen: {},
      ...state,
    } as PageState,
    subscribe: (f: (s: PageState) => void) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    send: vi.fn(),
    press: vi.fn(),
    choose: vi.fn(),
    move(p: Partial<PageState>) {
      c.state = { ...c.state, ...p };
      for (const f of listeners) f(c.state);
    },
  };
  return c;
}

const look: Adapter = {
  components: {
    button: (n, ctx) => {
      const b = h("x-button", { variant: n.p?.tone ?? "plain" }, ctx.text(n.p?.text));
      b.addEventListener("click", () => n.p?.on && ctx.press(n.k, n.p.on));
      return b;
    },
  },
  tokens: { ink: "#111", "--paper": "#fff" },
  theme: "dark",
};

describe("the renderer", () => {
  it("draws through the adapter, and plain HTML for the kinds it leaves out", () => {
    const c = page({ tree, cells: { n: 3 }, messages: { title: "Builds" } });
    const root = document.createElement("div");
    mount(root, c as unknown as PageClient, { adapter: look, lang: "en" });
    expect(root.querySelector("h2")?.textContent).toBe("Builds");
    expect(root.querySelector('[data-prx-key="root/n"]')?.textContent).toBe("3");
    const b = root.querySelector("x-button") as HTMLElement;
    expect(b.textContent).toBe("Add");
    b.click();
    expect(c.press).toHaveBeenCalledWith("root/add", "@click");
    expect(root.dataset.theme).toBe("dark");
    expect(root.style.getPropertyValue("--ink")).toBe("#111");
    expect(root.style.getPropertyValue("--paper")).toBe("#fff");
  });

  it("redraws only what a patch or a cell changed", () => {
    const c = page({ tree, cells: { n: 3 } });
    const root = document.createElement("div");
    mount(root, c as unknown as PageClient, { adapter: look, lang: "en" });
    const title = root.querySelector('[data-prx-key="root/title"]');
    const n = root.querySelector('[data-prx-key="root/n"]');
    const add = root.querySelector('[data-prx-key="root/add"]');
    c.move({ cells: { n: 4 } });
    expect(root.querySelector('[data-prx-key="root/title"]')).toBe(title);
    expect(root.querySelector('[data-prx-key="root/add"]')).toBe(add);
    expect(root.querySelector('[data-prx-key="root/n"]')).not.toBe(n);
    expect(root.querySelector('[data-prx-key="root/n"]')?.textContent).toBe("4");
    const next = apply(c.state.tree as Node, c.state.cells, [
      {
        op: "replace",
        key: "root/add",
        node: { k: "root/add", t: "button", p: { text: { v: "More" }, on: "@click" } },
      },
    ]);
    c.move(next);
    expect(root.querySelector('[data-prx-key="root/title"]')).toBe(title);
    expect(root.querySelector("x-button")?.textContent).toBe("More");
  });

  it("draws with the adapter set for every page, and translates with the host's words", () => {
    setAdapter(look);
    const c = page({ tree, cells: { n: 1 } });
    const root = document.createElement("div");
    const undo = mount(root, c as unknown as PageClient, {
      lang: "en",
      translate: (k) => `[${k}]`,
    });
    expect(root.querySelector("x-button")).not.toBeNull();
    expect(root.querySelector("h2")?.textContent).toBe("[title]");
    undo();
    expect(root.childElementCount).toBe(0);
  });

  it("marks content busy while a new address renders, but not its controls", () => {
    const c = page({
      tree: { k: "f", t: "form", c: [{ k: "f/q", t: "field", p: { name: "q" } }] },
      stale: true,
    });
    const root = document.createElement("div");
    mount(root, c as unknown as PageClient, { adapter: { components: {} }, lang: "en" });
    expect(root.querySelector("form")?.getAttribute("aria-busy")).toBeNull();
  });
});

describe("what a plugin draws", () => {
  it("gets no link to a script, and an unknown kind draws as nothing", () => {
    const bad: Node = {
      k: "root",
      t: "stack",
      c: [
        { k: "root/a", t: "link", p: { text: { v: "a" }, href: "javascript:alert(1)" } },
        { k: "root/b", t: "link", p: { text: { v: "b" }, href: "/builds" } },
        { k: "root/c", t: "nothing" as Node["t"] },
      ],
    };
    const root = document.createElement("div");
    mount(root, page({ tree: bad }) as unknown as PageClient, {
      adapter: { components: {} },
      lang: "en",
    });
    const links = root.querySelectorAll("a");
    expect(links[0]?.hasAttribute("href")).toBe(false);
    expect(links[1]?.getAttribute("href")).toBe("/builds");
    expect(root.querySelector('[data-prx-key="root/c"]')?.localName).toBe("span");
  });
});

describe("a new address", () => {
  it("marks content busy and back again, keeping every element", () => {
    const c = page({ tree, cells: { n: 1 } });
    const root = document.createElement("div");
    mount(root, c as unknown as PageClient, { adapter: look, lang: "en" });
    const n = root.querySelector('[data-prx-key="root/n"]');
    c.move({ stale: true });
    expect(root.querySelector('[data-prx-key="root/n"]')).toBe(n);
    expect(n?.getAttribute("aria-busy")).toBe("true");
    c.move({ stale: false });
    expect(n?.hasAttribute("aria-busy")).toBe(false);
  });
});
