import { describe, expect, it, vi } from "vitest";
import type { Context } from "../src/bridge/index.js";
import { framedElements } from "../src/bridge/index.js";

// serve, recorded: each frame's first context and the updates it was told.
const made = vi.hoisted(
  () =>
    [] as {
      context: Context;
      updates: Partial<Context>[];
      closed: boolean;
    }[],
);
vi.mock("../src/bridge/host.js", async (actual) => ({
  ...(await actual<typeof import("../src/bridge/host.js")>()),
  serve: (_h: unknown, context: Context) => {
    const s = { context, updates: [] as Partial<Context>[], closed: false };
    made.push(s);
    return { update: (n: Partial<Context>) => s.updates.push(n), close: () => (s.closed = true) };
  },
}));

const context: Omit<Context, "element"> = {
  plugin: "acme-editor",
  point: "file.editor",
  props: { repo: "shop", path: "README.md" },
  caller: { name: "Ada", role: "developer" },
  lang: "en",
  dir: "ltr",
  theme: "light",
  tokens: { "--ink": "#111" },
};

describe("framed elements", () => {
  it("tell every frame a new page context, and later frames start from it", () => {
    made.length = 0;
    const elements = framedElements({
      src: "https://ui.example/abc/",
      handlers: { call: async () => null, navigate: () => {} },
      context,
    });
    const send = () => {};
    const a = elements("acme-editor", { path: "a" }, send);
    const b = elements("acme-editor", { path: "b" }, send);
    elements.update({ theme: "dark", tokens: { "--ink": "#eee" } });
    expect(made.map((s) => s.updates)).toEqual([
      [{ theme: "dark", tokens: { "--ink": "#eee" } }],
      [{ theme: "dark", tokens: { "--ink": "#eee" } }],
    ]);

    // a frame's own element and fields stay its own
    a.set({ path: "c" });
    expect(made[0]?.updates.at(-1)).toEqual({
      element: { tag: "acme-editor", fields: { path: "c" } },
    });

    // a closed frame hears nothing more; a new one starts dark
    b.close();
    elements.update({ lang: "de", element: { tag: "acme-other", fields: {} } } as Partial<Context>);
    expect(made[1]?.closed).toBe(true);
    expect(made[1]?.updates).toHaveLength(1);
    expect(made[0]?.updates.at(-1)).toEqual({ lang: "de" });
    elements("acme-editor", { path: "d" }, send);
    expect(made[2]?.context).toMatchObject({
      theme: "dark",
      lang: "de",
      element: { tag: "acme-editor", fields: { path: "d" } },
    });
    expect(a.el.getAttribute("sandbox")).toBe("allow-scripts");
  });
});
