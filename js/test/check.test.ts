import { describe, expect, it } from "vitest";
import { opsRefusal, refusal, safeHref } from "../src/check.js";

describe("the worker's patches", () => {
  it("link to the host's paths or to https alone", () => {
    for (const ok of ["/builds", "/a?b=c", "https://example.com/x"])
      expect(safeHref(ok), ok).toBe(true);
    for (const bad of [
      "javascript:alert(1)",
      "//evil.example",
      "http://x",
      "data:text/html,x",
      "/a b",
      "\\\\x",
    ])
      expect(safeHref(bad), bad).toBe(false);
  });

  it("hold known elements with keys", () => {
    expect(refusal({ k: "r", t: "stack", c: [{ k: "r/a", t: "text" }] })).toBeUndefined();
    expect(refusal({ k: "r", t: "script" as never })).toBe('no element "script"');
    expect(refusal({ k: "", t: "text" })).toBe("an element without a key");
    expect(
      opsRefusal([
        {
          op: "children",
          key: "r",
          order: ["r/x"],
          add: [{ k: "r/x", t: "link", p: { href: "javascript:x" } }],
        },
      ]),
    ).toBe('link "javascript:x"');
  });
});
