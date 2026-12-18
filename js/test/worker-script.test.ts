import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// run evaluates worker.js in a worker's global of fakes: Go's support
// script defines Go, whose program sets prxPlugin and calls prxReady.
function run(opts: { imports?: boolean } = {}) {
  const src = readFileSync(join(import.meta.dirname, "..", "worker.js"), "utf8");
  const posted: Record<string, unknown>[] = [];
  const scope: Record<string, unknown> = {};
  const imported: string[] = [];
  class Go {
    importObject = {};
    run() {
      scope.prxPlugin = { call: (s: string) => JSON.stringify({ echo: JSON.parse(s) }) };
      (scope.prxReady as () => void)();
      return new Promise(() => {});
    }
  }
  const importScripts = (url: string) => {
    if (opts.imports === false) throw new Error("refused");
    imported.push(url);
  };
  const wasm = { instantiate: async () => ({}) };
  new Function("self", "postMessage", "importScripts", "Go", "WebAssembly", src)(
    scope,
    (m: Record<string, unknown>) => posted.push(m),
    importScripts,
    Go,
    wasm,
  );
  const send = (data: unknown) => (scope.onmessage as (e: { data: unknown }) => void)({ data });
  return { scope, posted, imported, send };
}

describe("worker.js", () => {
  it("loads Go's support script, runs the module and answers calls", async () => {
    const w = run();
    w.send({ module: {}, exec: "/b/wasm_exec.js" });
    await new Promise((r) => setTimeout(r, 0));
    expect(w.imported).toEqual(["/b/wasm_exec.js"]);
    expect(w.posted.some((m) => m.ready)).toBe(true);
    w.send({ id: 7, call: '{"op":"start"}' });
    const answer = w.posted.find((m) => m.id === 7);
    expect(JSON.parse(String(answer?.out))).toEqual({ echo: { op: "start" } });
    (w.scope.prxPush as (id: string, out: string) => void)("p1", "{}");
    expect(w.posted).toContainEqual({ push: "p1", out: "{}" });
  });

  it("says which step failed", () => {
    const w = run({ imports: false });
    w.send({ module: {}, exec: "/b/wasm_exec.js" });
    expect(w.posted).toContainEqual({ failed: "Error: refused", stage: "exec" });
    const idle = run();
    idle.send({ id: 1, call: "{}" });
    expect(idle.posted[0]?.stage).toBe("died");
  });
});
