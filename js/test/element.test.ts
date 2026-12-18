import { describe, expect, it, vi } from "vitest";
import { opsRefusal, refusal } from "../src/check.js";
import type { PageClient, PageState } from "../src/client.js";
import { type Elements, inPage, mount } from "../src/render.js";
import { apply } from "../src/tree.js";
import type { Node } from "../src/wire.js";

// A plugin's element as a test defines it: it counts how often it was
// made and keeps what it was set, as state of its own.
class Editor extends HTMLElement {
  static made = 0;
  doc = "";
  history: string[] = [];
  constructor() {
    super();
    Editor.made++;
  }
  set text(v: string) {
    this.history.push(v);
    this.doc = v;
  }
}
customElements.define("acme-editor", Editor);

const tree = (text: string, title = "Notes"): Node => ({
  k: "root",
  t: "stack",
  c: [
    { k: "root/title", t: "heading", p: { text: { v: title } } },
    {
      k: "root/box",
      t: "section",
      p: { text: { v: "Box" } },
      c: [
        {
          k: "root/box/ed",
          t: "element",
          p: {
            name: "acme-editor",
            text: { v: "Editor" },
            on: "@change",
            fields: { text: { v: text }, mode: { cell: "mode" } },
          },
        },
      ],
    },
  ],
});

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

const asClient = (c: ReturnType<typeof page>) => c as unknown as PageClient;

describe("the plugin's own element", () => {
  it("keeps its instance and state across prop patches, set as properties", () => {
    Editor.made = 0;
    const c = page({ tree: tree("a"), cells: { mode: "edit" } });
    const root = document.createElement("div");
    mount(root, asClient(c), { lang: "en", elements: inPage });
    const ed = root.querySelector("acme-editor") as Editor;
    expect(ed.doc).toBe("a");
    expect((ed as unknown as { mode: string }).mode).toBe("edit");
    const section = root.querySelector("[data-prx-key='root/box']");

    // a patch that replaces the element's node with new fields
    const next = apply(c.state.tree as Node, c.state.cells, [
      { op: "replace", key: "root/box/ed", node: tree("b").c?.[1]?.c?.[0] as Node },
    ]);
    c.move({ tree: next.tree });
    // a cell its field reads
    c.move({ cells: { mode: "read" } });

    expect(root.querySelector("acme-editor")).toBe(ed);
    expect(Editor.made).toBe(1);
    expect(ed.history).toEqual(["a", "b"]);
    expect((ed as unknown as { mode: string }).mode).toBe("read");
    // the section around it kept its DOM too: the element never moved
    expect(root.querySelector("[data-prx-key='root/box']")).toBe(section);
  });

  it("never draws inside it, nor moves it for a sibling, and sends its events up", async () => {
    const c = page({ tree: tree("a"), cells: {} });
    const root = document.createElement("div");
    mount(root, asClient(c), { lang: "en", elements: inPage });
    const ed = root.querySelector("acme-editor") as Editor;
    ed.append(document.createElement("textarea"));
    const section = root.querySelector("[data-prx-key='root/box']");
    let moved = 0;
    new MutationObserver((rs) => {
      moved += rs.filter((r) => [...r.removedNodes].includes(section as globalThis.Node)).length;
    }).observe(root, { childList: true, subtree: true });
    c.move({ tree: tree("b", "Other") });
    await new Promise((r) => setTimeout(r, 0));
    // a sibling's change leaves the element where it is
    expect(moved).toBe(0);
    expect(root.querySelector("h2, [data-prx-key='root/title']")?.textContent).toContain("Other");
    expect(root.querySelector("acme-editor")).toBe(ed);
    expect(ed.querySelector("textarea")).not.toBeNull();
    ed.dispatchEvent(
      new CustomEvent("prx-event", { detail: { name: "change", value: { dirty: true } } }),
    );
    expect(c.send).toHaveBeenCalledWith("root/box/ed", "@change", '{"dirty":true}', {
      event: "change",
    });
  });

  it("is made anew for another tag and closed when it goes", () => {
    const closed: string[] = [];
    const made: string[] = [];
    const elements: Elements = (tag, _f, _s) => {
      made.push(tag);
      return { el: document.createElement("div"), set: () => {}, close: () => closed.push(tag) };
    };
    const c = page({ tree: tree("a"), cells: {} });
    const root = document.createElement("div");
    const unmount = mount(root, asClient(c), { lang: "en", elements });
    const other = tree("a");
    const box = other.c?.[1]?.c?.[0];
    if (box?.p) box.p.name = "acme-viewer";
    c.move({ tree: other });
    c.move({ tree: { k: "root", t: "stack" } });
    unmount();
    expect(made).toEqual(["acme-editor", "acme-viewer"]);
    expect(closed).toEqual(["acme-editor", "acme-viewer"]);
  });

  it("stands as its label where the host mounts no elements", () => {
    const c = page({ tree: tree("a"), cells: {} });
    const root = document.createElement("div");
    mount(root, asClient(c), { lang: "en" });
    expect(
      root.querySelector("figure[data-element='acme-editor']")?.getAttribute("aria-label"),
    ).toBe("Editor");
  });

  it("is refused as one of the host's look, with children, or with fields elsewhere", () => {
    const el = (p: Node["p"], c?: Node[]): Node => ({
      k: "x",
      t: "element",
      p,
      ...(c ? { c } : {}),
    });
    expect(refusal(el({ name: "acme-editor" }))).toBeUndefined();
    expect(refusal(el({ name: "piperun-button" }))).toBeDefined();
    expect(refusal(el({ name: "editor" }))).toBeDefined();
    expect(refusal(el({ name: "acme-editor" }, [{ k: "x/y", t: "text" }]))).toBeDefined();
    expect(refusal({ k: "x", t: "text", p: { fields: { a: { v: 1 } } } })).toBeDefined();
    expect(refusal(el({ name: "acme-editor", fields: { "inner-html": { v: 1 } } }))).toBeDefined();
    expect(refusal(el({ name: "acme-editor", fields: { repo_id: { v: 1 } } }))).toBeUndefined();
    expect(
      opsRefusal([{ op: "replace", key: "x", node: el({ name: "piperun-x" }) }]),
    ).toBeDefined();
  });
});
