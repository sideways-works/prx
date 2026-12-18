import { describe, expect, it } from "vitest";
import { framePolicyFor } from "../src/bridge/index.js";

describe("the frame policy", () => {
  it("names the UI's origin beside 'self', as prx.FramePolicyFor does", () => {
    expect(framePolicyFor("https://ui.example", "https://forge.example")).toBe(
      "default-src 'none'; script-src 'self' https://ui.example 'wasm-unsafe-eval'; worker-src 'self' https://ui.example blob:; connect-src 'self' https://ui.example; style-src 'self' https://ui.example; img-src 'self' https://ui.example data:; font-src 'self' https://ui.example; base-uri 'none'; form-action 'none'; frame-ancestors https://forge.example",
    );
    expect(framePolicyFor("https://ui.example")).toMatch(/; frame-ancestors 'none'$/);
  });
});
