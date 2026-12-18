import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { BrowserFailure, forgetWorkers, pluginWorker } from "../src/worker.js";
import { FakeWorker, fakeFetch, tick } from "./fakes.js";

// the smallest module there is
const empty = new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0]);

// echo answers each call with the op it got, as the plugin's program would
// answer its page.
function echo(w: FakeWorker, m: Record<string, unknown>) {
  if (m.module) w.answer({ ready: true });
  else if (typeof m.call === "string") {
    const call = JSON.parse(m.call);
    w.answer({ id: m.id, out: JSON.stringify({ tree: { k: call.op, t: "stack" } }) });
  }
}

beforeEach(() => {
  forgetWorkers();
  FakeWorker.all = [];
  FakeWorker.onPost = echo;
  vi.stubGlobal("Worker", FakeWorker);
  vi.stubGlobal("fetch", fakeFetch({ "/b/": () => empty }).f);
});

afterEach(() => vi.unstubAllGlobals());

describe("the plugin's worker", () => {
  it("starts once a build, posts the module and Go's support script, and answers calls", async () => {
    const opts = { script: "/prx-worker.js", headers: () => ({ Authorization: "Bearer t" }) };
    const w = await pluginWorker("/b/one/plugin.wasm", opts);
    const again = await pluginWorker("/b/one/plugin.wasm", opts);
    expect(FakeWorker.all).toHaveLength(1);
    expect(FakeWorker.all[0]?.url).toBe("/prx-worker.js");
    const start = FakeWorker.all[0]?.posted[0];
    expect(start?.module).toBeInstanceOf(WebAssembly.Module);
    expect(String(start?.exec)).toMatch(/\/b\/one\/wasm_exec\.js$/);
    const out = await again.call({ op: "start", page_id: "p1" });
    expect(out.tree?.k).toBe("start");
    expect(w).toBe(again);
  });

  it("hands a page its pushes, those before it listens too", async () => {
    const w = await pluginWorker("/b/two/plugin.wasm", { script: "/w.js" });
    const fw = FakeWorker.all[0];
    fw?.answer({ push: "p1", out: JSON.stringify({ ops: [{ op: "cell", id: "a", v: 1 }] }) });
    const heard: unknown[] = [];
    w.listen(
      "p1",
      (o) => heard.push(o),
      () => {},
    );
    fw?.answer({ push: "p1", out: JSON.stringify({ pending: true }) });
    expect(heard).toEqual([{ ops: [{ op: "cell", id: "a", v: 1 }] }, { pending: true }]);
  });

  it("fails with its stage when the program doesn't start", async () => {
    FakeWorker.onPost = (w, m) => m.module && w.answer({ failed: "no Go", stage: "exec" });
    const e = await pluginWorker("/b/three/plugin.wasm", { script: "/w.js" }).catch((x) => x);
    expect(e).toBeInstanceOf(BrowserFailure);
    expect(e.stage).toBe("exec");
    expect(FakeWorker.all[0]?.terminated).toBe(true);
  });

  it("dies for every page when a call isn't answered in time", async () => {
    FakeWorker.onPost = (w, m) => m.module && w.answer({ ready: true });
    const w = await pluginWorker("/b/four/plugin.wasm", { script: "/w.js", answerWithin: 10 });
    let dead: BrowserFailure | undefined;
    w.listen(
      "p1",
      () => {},
      (e) => {
        dead = e;
      },
    );
    const e = await w.call({ op: "event", page_id: "p1" }).catch((x) => x);
    expect(e.stage).toBe("timeout");
    expect(dead?.stage).toBe("timeout");
  });

  it("fails to fetch a build the host doesn't serve", async () => {
    const e = await pluginWorker("/elsewhere.wasm", { script: "/w.js" }).catch((x) => x);
    expect(e.stage).toBe("fetch");
  });

  it("closes a released page, and ends once the last one stays gone", async () => {
    const w = await pluginWorker("/b/five/plugin.wasm", { script: "/w.js", lingerFor: 5 });
    w.release("p1");
    await tick();
    const fw = FakeWorker.all[0];
    expect(fw?.posted.some((m) => typeof m.call === "string" && m.call.includes('"close"'))).toBe(
      true,
    );
    await new Promise((r) => setTimeout(r, 20));
    expect(fw?.terminated).toBe(true);
  });
});
