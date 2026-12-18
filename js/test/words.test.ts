import { describe, expect, it } from "vitest";
import { messages, raw, text } from "../src/words.js";

describe("words", () => {
  const t = messages(
    {
      title: "Builds of {{repo}}",
      runs: { count_one: "{{count}} run", count_other: "{{count}} runs" },
    },
    "en",
  );

  it("resolves keys with their arguments, cells and plain values", () => {
    const cells = { n: 1200, repo: "shop" };
    expect(text({ key: "title", args: { repo: { cell: "repo" } } }, cells, t, "en")).toBe(
      "Builds of shop",
    );
    expect(text({ cell: "n" }, cells, t, "en")).toBe("1,200");
    expect(text({ cell: "n" }, cells, t, "de")).toBe("1.200");
    expect(text({ v: true }, cells, t, "en")).toBe("true");
    expect(text(undefined, cells, t, "en")).toBe("");
    expect(raw({ cell: "n" }, cells)).toBe(1200);
    expect(raw({ key: "title" }, cells)).toBeUndefined();
  });

  it("chooses a plural's form by its count, and shows a missing key as itself", () => {
    expect(t("runs.count", { count: 1 })).toBe("1 run");
    expect(t("runs.count", { count: 3 })).toBe("3 runs");
    expect(t("missing", {})).toBe("missing");
  });
});
