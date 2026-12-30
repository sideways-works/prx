import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PageClient } from "../src/client.js";
import type { Node, Rendered } from "../src/wire.js";
import { forgetWorkers } from "../src/worker.js";
import { FakeSocket, FakeWorker, fakeFetch, tick } from "./fakes.js";

const tree: Node = {
  k: "root",
  t: "stack",
  c: [
    { k: "root/n", t: "text", p: { text: { cell: "n" } } },
    { k: "root/add", t: "button", p: { text: { key: "add" }, on: "@click" } },
  ],
};

const first: Rendered = { page: "open-1", seq: 1, tree, cells: { n: 0 }, messages: { add: "Add" } };

let routes: Record<string, (init?: RequestInit) => unknown>;
let calls: { url: string; init?: RequestInit }[];

beforeEach(() => {
  forgetWorkers();
  FakeSocket.all = [];
  FakeWorker.all = [];
  routes = { "/x/pages/p?": () => first };
  const ff = fakeFetch(() => routes);
  calls = ff.calls;
  vi.stubGlobal("fetch", ff.f);
  vi.stubGlobal("WebSocket", FakeSocket);
  vi.stubGlobal("Worker", FakeWorker);
});

afterEach(() => vi.unstubAllGlobals());

const open = (props = { repo: "shop" }) =>
  new PageClient({
    base: "/x/pages/p",
    page: "p",
    props,
    lang: "en",
    token: () => "tok",
    again: 0,
  });

describe("the page socket", () => {
  it("renders first from a request, then joins the socket with the page's id", async () => {
    const c = open();
    await tick();
    await tick();
    expect(calls[0]?.url).toBe("/x/pages/p?repo=shop&lang=en");
    expect(new Headers(calls[0]?.init?.headers).get("Authorization")).toBe("Bearer tok");
    expect(c.state.tree).toEqual(tree);
    expect(c.state.messages).toEqual({ add: "Add" });
    const s = FakeSocket.all[0];
    expect(s?.url).toMatch(/^ws:\/\/[^/]+\/x\/pages\/p\/live$/);
    s?.open();
    expect(s?.sent[0]).toEqual({
      token: "tok",
      page: "open-1",
      lang: "en",
      props: { repo: "shop" },
    });
    c.close();
  });

  it("sends an event, shows it pending, and applies its patch in order", async () => {
    const c = open();
    await tick();
    await tick();
    const s = FakeSocket.all[0];
    s?.open();
    const drawn = c.state.tree;
    const id = c.press("root/add", "@click");
    expect(c.state.pressed["root/add"]).toBe(id);
    expect(s?.sent[1]).toEqual({ id, key: "root/add", action: "@click" });
    s?.push({ type: "patch", seq: 2, event: id, ops: [{ op: "cell", id: "n", v: 1 }] });
    expect(c.state.cells).toEqual({ n: 1 });
    expect(c.state.pressed).toEqual({});
    expect(c.state.tree).toBe(drawn);
    s?.push({ type: "refused", seq: 3, event: 99, message: "no" });
    expect(c.state.notice).toEqual({ v: "no" });
    c.close();
  });

  it("starts over when a patch is lost", async () => {
    const c = open();
    await tick();
    await tick();
    const s = FakeSocket.all[0];
    s?.open();
    s?.push({ type: "patch", seq: 5, ops: [{ op: "cell", id: "n", v: 9 }] });
    expect(c.state.cells).toEqual({ n: 0 });
    expect(s?.readyState).toBe(3);
    c.close();
  });

  it("moves to new props without opening anew", async () => {
    const c = open();
    await tick();
    await tick();
    const s = FakeSocket.all[0];
    s?.open();
    c.setProps({ repo: "docs" });
    expect(c.state.going).toBe(true);
    expect(c.state.stale).toBe(true);
    const sent = s?.sent.at(-1) as Record<string, unknown>;
    expect(sent).toMatchObject({ type: "props", props: { repo: "docs" } });
    s?.push({ type: "patch", seq: 2, event: sent.id, ops: [] });
    expect(c.state.going).toBe(false);
    expect(c.state.stale).toBe(false);
    c.close();
  });

  it("says the page failed when the host refuses it", async () => {
    routes = {};
    const c = open();
    await tick();
    await tick();
    expect(c.state.failed).toBe(true);
    FakeSocket.all[0]?.close(4403);
    expect(c.state.failed).toBe(true);
    c.close();
  });

  it("hands the page to the worker once it draws the same tree, and events go there", async () => {
    routes["/b/"] = () => new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0]);
    routes["/x/pages/p?"] = () => ({
      ...first,
      wasm: "/b/p.wasm",
      env: { props: { repo: "shop" } },
    });
    FakeWorker.onPost = (w, m) => {
      if (m.module) w.answer({ ready: true });
      else if (typeof m.call === "string") {
        const call = JSON.parse(m.call);
        const out =
          call.op === "start"
            ? { tree }
            : call.op === "event"
              ? { ops: [{ op: "cell", id: "n", v: 5 }], cells: { n: 5 } }
              : {};
        w.answer({ id: m.id, out: JSON.stringify(out) });
      }
    };
    const c = new PageClient({
      base: "/x/pages/p",
      page: "p",
      props: { repo: "shop" },
      lang: "en",
      again: 0,
      worker: { script: "/prx-worker.js" },
    });
    for (let i = 0; i < 10 && !c.state.local; i++) await new Promise((r) => setTimeout(r, 5));
    expect(c.state.local).toBe(true);
    const s = FakeSocket.all[0];
    s?.open();
    c.send("root/add", "@click");
    for (let i = 0; i < 10 && c.state.cells.n !== 5; i++) await tick();
    expect(c.state.cells).toEqual({ n: 5 });
    expect(s?.sent.at(-1)).toEqual({ type: "cells", cells: { n: 5 } });
    c.close();
  });

  it("hands the page to the worker only once the host answered what it was sent", async () => {
    routes["/b/"] = () => new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0]);
    routes["/x/pages/p?"] = () => ({ ...first, wasm: "/b/p.wasm", env: {} });
    const starts: Record<string, unknown>[] = [];
    let held: (() => void) | undefined;
    FakeWorker.onPost = (w, m) => {
      if (m.module) w.answer({ ready: true });
      else if (typeof m.call === "string") {
        const call = JSON.parse(m.call);
        const answer = () => w.answer({ id: m.id, out: JSON.stringify({ tree }) });
        if (call.op !== "start") w.answer({ id: m.id, out: "{}" });
        else if (starts.push(call) === 1) held = answer;
        else answer();
      }
    };
    const logged: string[] = [];
    const c = new PageClient({
      base: "/x/pages/p",
      page: "p",
      props: {},
      lang: "en",
      again: 0,
      worker: { script: "/prx-worker.js" },
      log: (what) => logged.push(what),
    });
    for (let i = 0; i < 10 && !held; i++) await new Promise((r) => setTimeout(r, 5));
    const s = FakeSocket.all[0];
    s?.open();
    // the server holds the page: the event goes to it, and its answer waits
    const id = c.press("root/add", "@click");
    expect(s?.sent.at(-1)).toEqual({ id, key: "root/add", action: "@click" });
    held?.();
    for (let i = 0; i < 10 && !logged.includes("takeover waits"); i++) await tick();
    expect(logged).toContain("takeover waits");
    expect(c.state.local).toBe(false);
    s?.push({ type: "patch", seq: 2, event: id, ops: [{ op: "cell", id: "n", v: 1 }] });
    for (let i = 0; i < 10 && !c.state.local; i++) await tick();
    expect(c.state.local).toBe(true);
    expect(c.state.cells).toEqual({ n: 1 });
    expect(starts).toHaveLength(2);
    expect(starts[1]?.cells).toEqual({ n: 1 });
    c.close();
  });

  it("keeps the worker's cells from a late answer to what the server was sent", async () => {
    routes["/b/"] = () => new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0]);
    routes["/x/pages/p?"] = () => ({ ...first, wasm: "/b/p.wasm", env: {} });
    const ops: string[] = [];
    let held: (() => void) | undefined;
    FakeWorker.onPost = (w, m) => {
      if (m.module) w.answer({ ready: true });
      else if (typeof m.call === "string") {
        const call = JSON.parse(m.call);
        ops.push(call.op);
        const answer = () =>
          w.answer({ id: m.id, out: JSON.stringify(call.op === "start" ? { tree } : {}) });
        if (call.op === "start" && !held) held = answer;
        else answer();
      }
    };
    const c = new PageClient({
      base: "/x/pages/p",
      page: "p",
      props: {},
      lang: "en",
      again: 0,
      worker: { script: "/prx-worker.js" },
    });
    for (let i = 0; i < 10 && !held; i++) await new Promise((r) => setTimeout(r, 5));
    const s = FakeSocket.all[0];
    s?.open();
    const id = c.press("root/add", "@click");
    held?.();
    s?.push({ type: "patch", seq: 2, event: id, ops: [{ op: "cell", id: "n", v: 1 }] });
    for (let i = 0; i < 10 && !c.state.local; i++) await tick();
    expect(c.state.local).toBe(true);
    // the host answers the same event again, once the worker holds the page
    s?.push({ type: "patch", seq: 3, event: id, ops: [{ op: "cell", id: "n", v: 7 }] });
    for (let i = 0; i < 5; i++) await tick();
    expect(ops).not.toContain("cells");
    expect(c.state.local).toBe(true);
    c.close();
  });

  it("leaves the browser when the worker draws what the host wouldn't keep", async () => {
    routes["/b/"] = () => new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0]);
    routes["/x/pages/q?"] = () => ({ ...first, wasm: "/b/q.wasm", env: {} });
    FakeWorker.onPost = (w, m) => {
      if (m.module) w.answer({ ready: true });
      else if (typeof m.call === "string") {
        const call = JSON.parse(m.call);
        w.answer({ id: m.id, out: JSON.stringify(call.op === "start" ? { tree } : {}) });
      }
    };
    const c = new PageClient({
      base: "/x/pages/q",
      page: "q",
      props: {},
      lang: "en",
      again: 0,
      worker: { script: "/prx-worker.js" },
    });
    for (let i = 0; i < 10 && !c.state.local; i++) await new Promise((r) => setTimeout(r, 5));
    expect(c.state.local).toBe(true);
    const bad = { k: "root/n", t: "link", p: { href: "javascript:alert(1)" } };
    const pushed = JSON.stringify({ ops: [{ op: "replace", key: "root/n", node: bad }] });
    // the worker pushes to the page by its own id, which the first call named
    const id = JSON.parse(
      String(FakeWorker.all[0]?.posted.find((m) => typeof m.call === "string")?.call),
    ).page_id;
    FakeWorker.all[0]?.answer({ push: id, out: pushed });
    expect(c.state.local).toBe(false);
    expect(JSON.stringify(c.state.tree)).not.toContain("javascript");
    c.close();
  });

  it("stops and says why when the browser can't run a page whose fallback is off", async () => {
    routes["/x/pages/p?"] = () => ({ ...first, wasm: "/none.wasm", env: {}, fallback: false });
    const c = new PageClient({
      base: "/x/pages/p",
      page: "p",
      props: {},
      lang: "en",
      again: 0,
      worker: { script: "/prx-worker.js" },
    });
    for (let i = 0; i < 10 && !c.state.broken; i++) await tick();
    expect(c.state.broken?.stage).toBe("fetch");
    c.close();
  });
});
