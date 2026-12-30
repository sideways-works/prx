// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  attach,
  BridgeError,
  type BridgeHandler,
  bridgesRefusal,
  type Context,
  connect,
  direct,
  forget,
  type Handlers,
  hrefRefusal,
  routeRefusal,
  serve,
} from "../src/bridge/index.js";

const context: Context = {
  plugin: "acme-editor",
  point: "file.editor",
  props: { repo: "shop", path: "README.md" },
  caller: { name: "Ada", role: "developer" },
  lang: "en",
  dir: "ltr",
  theme: "light",
  tokens: { "--ink": "#111" },
};

const tick = () => new Promise((r) => setTimeout(r, 0));

// handlers records what reaches the host.
function handlers(over: Partial<Handlers> = {}) {
  const seen = {
    calls: [] as unknown[],
    navigated: [] as string[],
    emits: [] as unknown[],
    refused: [] as string[],
  };
  const h: Handlers = {
    call: async (route, body) => {
      seen.calls.push({ route, body });
      return { route, body };
    },
    navigate: (href) => {
      seen.navigated.push(href);
    },
    emit: (name, value) => seen.emits.push([name, value]),
    refused: (why) => seen.refused.push(why),
    confirm: async () => true,
    ...over,
  };
  return { h, seen };
}

describe("the checks", () => {
  it("takes a route relative to the plugin's own", () => {
    for (const ok of ["files/read", "files/read?path=a%20b", "v1/items/42"])
      expect(routeRefusal(ok), ok).toBeUndefined();
    for (const bad of [
      "",
      "/files",
      "../admin",
      "files/../../admin",
      "files//read",
      "https://evil.example/x",
      "files:read",
      "files/%2e%2e/admin",
      "files\\read",
      "files#x",
      "files read",
      "files/./read",
    ])
      expect(routeRefusal(bad), bad).toBeDefined();
  });

  it("takes an app path or an http(s) address", () => {
    for (const ok of ["/repos/shop", "https://example.com/a", "http://example.com/"])
      expect(hrefRefusal(ok), ok).toBeUndefined();
    for (const bad of [
      "javascript:alert(1)",
      "//evil.example/",
      "data:text/html,x",
      "vbscript:x",
      "repos/shop",
      "https://a b",
      "/a\\b",
      "http:/x",
    ])
      expect(hrefRefusal(bad), bad).toBeDefined();
  });
});

describe("a direct host", () => {
  it("answers the context and the plugin's routes", async () => {
    const { h, seen } = handlers();
    const d = direct(h, context);
    expect(d.host.mode).toBe("direct");
    expect(await d.host.context()).toEqual(context);
    expect(await d.host.call("files/read", { path: "a" })).toEqual({
      route: "files/read",
      body: { path: "a" },
    });
    expect(seen.calls).toEqual([{ route: "files/read", body: { path: "a" } }]);
  });

  it("refuses a route or an address before the host sees it", async () => {
    const { h, seen } = handlers();
    const { host } = direct(h, context);
    await expect(host.call("../admin")).rejects.toMatchObject({ code: "refused" });
    await expect(host.navigate("javascript:alert(1)")).rejects.toMatchObject({ code: "refused" });
    await expect(host.navigate("//evil.example")).rejects.toMatchObject({ code: "refused" });
    await host.navigate("/repos/shop");
    expect(seen.calls).toEqual([]);
    expect(seen.navigated).toEqual(["/repos/shop"]);
  });

  it("ends a request at its deadline and aborts the host's work", async () => {
    let signal: AbortSignal | undefined;
    const { h } = handlers({
      call: (_r, _b, s) => {
        signal = s;
        return new Promise(() => {});
      },
    });
    const { host } = direct(h, context);
    await expect(host.call("slow", undefined, { deadline: 20 })).rejects.toMatchObject({
      code: "deadline",
    });
    await tick();
    expect(signal?.aborted).toBe(true);
  });

  it("cancels a request", async () => {
    let signal: AbortSignal | undefined;
    const { h } = handlers({
      call: (_r, _b, s) => {
        signal = s;
        return new Promise(() => {});
      },
    });
    const { host } = direct(h, context);
    const ctl = new AbortController();
    const p = host.call("slow", undefined, { signal: ctl.signal });
    await tick();
    ctl.abort();
    await expect(p).rejects.toMatchObject({ code: "canceled" });
    await tick();
    expect(signal?.aborted).toBe(true);
  });

  it("passes the host's failure with its words", async () => {
    const { h } = handlers({
      call: async () => {
        throw new Error("no such file");
      },
    });
    const { host } = direct(h, context);
    const e = await host.call("files/read").catch((x: unknown) => x);
    expect(e).toBeInstanceOf(BridgeError);
    expect(e).toMatchObject({ code: "failed", message: "no such file" });
  });

  it("pushes a topic until unsubscribed", async () => {
    let push: ((d: unknown) => void) | undefined;
    let signal: AbortSignal | undefined;
    const { h } = handlers({
      subscribe: (_t, p, s) => {
        push = p;
        signal = s;
      },
    });
    const { host } = direct(h, context);
    const got: unknown[] = [];
    const stop = host.subscribe("repo.push", (d) => got.push(d));
    await tick();
    push?.({ ref: "main" });
    await tick();
    stop();
    await tick();
    expect(signal?.aborted).toBe(true);
    push?.({ ref: "late" });
    await tick();
    expect(got).toEqual([{ ref: "main" }]);
  });

  it("refuses a topic when the host has none", async () => {
    const { h } = handlers();
    const { host } = direct(h, context);
    const err = await new Promise((resolve) => host.subscribe("x", () => {}, { onError: resolve }));
    expect(err).toMatchObject({ code: "refused" });
  });

  it("tells the host what the UI emits, checked", async () => {
    const { h, seen } = handlers();
    const { host } = direct(h, context);
    host.emit("height", 320);
    host.emit("dirty", true);
    host.emit("title", "README.md");
    host.emit("shows", false);
    expect(() => host.emit("height", -1)).toThrow(BridgeError);
    expect(() => host.emit("dirty", "yes" as never)).toThrow(BridgeError);
    await tick();
    expect(seen.emits).toEqual([
      ["height", 320],
      ["dirty", true],
      ["title", "README.md"],
      ["shows", false],
    ]);
  });

  it("tells the UI a new context", async () => {
    const { h } = handlers();
    const d = direct(h, context);
    const seen: Context[] = [];
    d.host.onContext((c) => seen.push(c));
    d.update({ theme: "dark", lang: "he", dir: "rtl" });
    await tick();
    expect(seen[0]).toMatchObject({ theme: "dark", lang: "he", dir: "rtl" });
    expect(() => d.update({ theme: "pink" as never })).toThrow(BridgeError);
  });

  it("asks the host and toasts", async () => {
    const toasts: unknown[] = [];
    const { h } = handlers({
      toast: (m, t) => toasts.push([m, t]),
      confirm: async (m) => m === "Discard?",
    });
    const { host } = direct(h, context);
    expect(await host.confirm("Discard?")).toBe(true);
    await host.toast("Saved", "success");
    expect(toasts).toEqual([["Saved", "success"]]);
    await expect(host.toast("Saved", "loud" as never)).rejects.toMatchObject({ code: "refused" });
  });

  it("passes the element's events and refuses an element of the host's look", async () => {
    const events: unknown[] = [];
    const { h } = handlers({ event: (name, value) => void events.push([name, value]) });
    const d = direct(h, { ...context, element: { tag: "acme-editor", fields: { text: "a" } } });
    expect((await d.host.context()).element).toEqual({ tag: "acme-editor", fields: { text: "a" } });
    await d.host.event("change", { dirty: true });
    await expect(d.host.event("Bad Name")).rejects.toMatchObject({ code: "refused" });
    expect(events).toEqual([["change", { dirty: true }]]);
    expect(() => direct(h, { ...context, element: { tag: "piperun-button", fields: {} } })).toThrow(
      BridgeError,
    );
  });

  it("refuses everything once closed", async () => {
    const { h } = handlers();
    const d = direct(h, context);
    d.close();
    await expect(d.host.call("files/read")).rejects.toMatchObject({ code: "closed" });
  });

  it("is found from an element inside the attached one", () => {
    const { h } = handlers();
    const { host } = direct(h, context);
    const outer = document.createElement("acme-editor");
    const inner = document.createElement("div");
    const shadow = outer.attachShadow({ mode: "open" });
    shadow.append(inner);
    attach(outer, host);
    expect(connect(inner)).toBe(host);
  });
});

// A window as the bridge sees one: a target of messages, with an origin,
// whose postMessage delivers only to the origin it names.
type Win = EventTarget & {
  origin: string;
  parent: Win;
  location: { hash: string };
  postMessage(data: unknown, target: string, transfer?: MessagePort[]): void;
};

function win(origin: string, parentOf?: Win): Win {
  const w = new EventTarget() as Win;
  w.origin = origin;
  w.parent = parentOf ?? w;
  w.location = { hash: "" };
  return w;
}

// wire makes from's postMessage deliver to to.
function wire(from: Win, to: Win) {
  const deliver = to.postMessage?.bind(to);
  to.postMessage = (data, target, transfer = []) => {
    deliver?.(data, target, transfer);
    if (target !== "*" && target !== to.origin) return;
    const e = Object.assign(new Event("message"), {
      data: structuredClone(data),
      origin: from.origin,
      source: from,
      ports: transfer,
    });
    setTimeout(() => to.dispatchEvent(e), 0);
  };
}

const hostOrigin = "https://forge.example";

function frame(opts: { hostOrigin?: string; frameOrigin?: string } = {}) {
  const parent = win(hostOrigin);
  const child = win(opts.frameOrigin ?? "null", parent);
  child.location.hash = `#prx-host=${encodeURIComponent(opts.hostOrigin ?? hostOrigin)}`;
  wire(child, parent);
  wire(parent, child);
  return { parent, child, iframe: { contentWindow: child } as unknown as HTMLIFrameElement };
}

describe("a bridged host", () => {
  afterEach(() => forget());

  it("answers a sandboxed frame over its port", async () => {
    const { parent, child, iframe } = frame();
    const { h, seen } = handlers();
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    const host = connect(undefined, { window: child as unknown as Window });
    expect(host.mode).toBe("bridged");
    expect(await host.context()).toEqual(context);
    expect(await host.call("files/read", { path: "a" })).toEqual({
      route: "files/read",
      body: { path: "a" },
    });
    const themes: string[] = [];
    host.onContext((c) => themes.push(c.theme));
    served.update({ theme: "dark" });
    await vi.waitFor(() => expect(themes).toEqual(["dark"]));
    host.emit("height", 200);
    await vi.waitFor(() => expect(seen.emits).toEqual([["height", 200]]));
    served.close();
  });

  it("waits for a host that starts listening late", async () => {
    const { parent, child, iframe } = frame();
    const host = connect(undefined, { window: child as unknown as Window });
    const answer = host.context();
    await new Promise((r) => setTimeout(r, 300));
    const served = serve(handlers().h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    expect(await answer).toEqual(context);
    served.close();
  });

  it("can't reach a host of another origin than its address names", async () => {
    const { parent, child, iframe } = frame({ hostOrigin: "https://other.example" });
    const served = serve(handlers().h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    const host = connect(undefined, { window: child as unknown as Window, handshake: 400 });
    await expect(host.context()).rejects.toMatchObject({ code: "unreachable" });
    served.close();
  });

  it("answers no frame of another origin, nor another window", async () => {
    const { parent, child, iframe } = frame({ frameOrigin: "https://evil.example" });
    const { h, seen } = handlers();
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    const host = connect(undefined, { window: child as unknown as Window, handshake: 400 });
    await expect(host.context()).rejects.toMatchObject({ code: "unreachable" });
    expect(seen.refused.some((w) => w.includes("https://evil.example"))).toBe(true);
    served.close();
    forget();

    const other = frame();
    const stranger = win("null", other.parent);
    stranger.location.hash = other.child.location.hash;
    wire(stranger, other.parent);
    wire(other.parent, stranger);
    const s2 = serve(handlers().h, context, {
      frame: other.iframe,
      origin: "null",
      window: other.parent as unknown as Window,
    });
    const h2 = connect(undefined, { window: stranger as unknown as Window, handshake: 400 });
    await expect(h2.context()).rejects.toMatchObject({ code: "unreachable" });
    s2.close();
  });

  it("ends what a frame asked before it loaded anew", async () => {
    const { parent, child, iframe } = frame();
    const signals: AbortSignal[] = [];
    const { h } = handlers({
      subscribe: (_topic, _push, signal) => {
        signals.push(signal);
      },
    });
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    const ports: MessagePort[] = [];
    child.addEventListener("message", (e) => {
      const p = (e as MessageEvent).ports[0];
      if (p) ports.push(p);
    });
    child.parent.postMessage({ prx: "prx-bridge-hello", v: 1, nonce: "a" }, hostOrigin);
    await vi.waitFor(() => expect(ports).toHaveLength(1));
    const first = ports[0];
    if (!first) throw new Error("no port");
    first.postMessage({ t: "req", id: 1, deadline: 1000, req: { op: "subscribe", topic: "t" } });
    await vi.waitFor(() => expect(signals).toHaveLength(1));
    expect(signals[0]?.aborted).toBe(false);
    child.parent.postMessage({ prx: "prx-bridge-hello", v: 1, nonce: "b" }, hostOrigin);
    await vi.waitFor(() => expect(ports).toHaveLength(2));
    expect(signals[0]?.aborted).toBe(true);
    for (const p of ports) p.close();
    served.close();
  });

  it("checks again what comes over the port", async () => {
    const { parent, child, iframe } = frame();
    const { h, seen } = handlers();
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    let port: MessagePort | undefined;
    child.addEventListener("message", (e) => {
      port = (e as MessageEvent).ports[0];
    });
    child.parent.postMessage({ prx: "prx-bridge-hello", v: 1, nonce: "n" }, hostOrigin);
    await vi.waitFor(() => expect(port).toBeDefined());
    const answers: unknown[] = [];
    if (!port) throw new Error("no port");
    port.onmessage = (e) => answers.push(e.data);
    port.postMessage({ t: "req", id: 1, deadline: 1000, req: { op: "call", route: "../admin" } });
    port.postMessage({
      t: "req",
      id: 2,
      deadline: 1000,
      req: { op: "navigate", href: "javascript:x" },
    });
    port.postMessage({ t: "emit", name: "height", value: "tall" });
    await vi.waitFor(() => expect(answers).toHaveLength(2));
    expect(answers).toMatchObject([
      { t: "res", id: 1, ok: false, code: "refused" },
      { t: "res", id: 2, ok: false, code: "refused" },
    ]);
    expect(seen.calls).toEqual([]);
    expect(seen.navigated).toEqual([]);
    await vi.waitFor(() => expect(seen.refused).toHaveLength(3));
    expect(seen.emits).toEqual([]);
    port.close();
    served.close();
  });
});

// notes is a host's named bridge that answers its "read" call, refuses
// "write" as a host refuses a call the plugin or viewer may not make, and
// records each call that reaches it.
function notes() {
  const seen: unknown[] = [];
  const b: BridgeHandler = async (op, args) => {
    seen.push({ op, args });
    if (op === "write") throw new BridgeError("refused", "the viewer may not write notes");
    return { op, args };
  };
  return { b, seen };
}

describe("named bridges", () => {
  afterEach(() => forget());

  it("checks a host's bridge names", () => {
    expect(bridgesRefusal(["notes", "search-index"])).toBeUndefined();
    expect(bridgesRefusal(["Notes"])).toBeDefined();
    expect(bridgesRefusal(["notes", "notes"])).toBeDefined();
    expect(bridgesRefusal(["prx-notes"])).toBeDefined();
    expect(bridgesRefusal("notes")).toBeDefined();
    expect(bridgesRefusal(Array.from({ length: 33 }, (_, i) => `b${i}`))).toBeDefined();
    const { h } = handlers({ bridges: { "Not A Name": notes().b } });
    expect(() => direct(h, context)).toThrow(BridgeError);
  });

  it("answers an offered bridge's call in the page", async () => {
    const n = notes();
    const { h } = handlers({ bridges: { notes: n.b } });
    const { host } = direct(h, context);
    expect(await host.bridges()).toEqual(["notes"]);
    expect(await host.bridge("notes").call("read", { id: "a" })).toEqual({
      op: "read",
      args: { id: "a" },
    });
    expect(n.seen).toEqual([{ op: "read", args: { id: "a" } }]);
  });

  it("rejects an unoffered bridge's call as unoffered, before the host sees it", async () => {
    const n = notes();
    const { h, seen } = handlers({ bridges: { notes: n.b } });
    const { host } = direct(h, context);
    const e = await host
      .bridge("search")
      .call("read")
      .catch((e: unknown) => e);
    expect(e).toBeInstanceOf(BridgeError);
    expect(e).toMatchObject({ code: "unoffered" });
    expect(n.seen).toEqual([]);
    expect(seen.refused).toEqual([]);
  });

  it("passes the host's refusal of a call as refused", async () => {
    const n = notes();
    const { h } = handlers({ bridges: { notes: n.b } });
    const { host } = direct(h, context);
    await expect(host.bridge("notes").call("write", { id: "a" })).rejects.toMatchObject({
      code: "refused",
      message: "the viewer may not write notes",
    });
    await expect(host.bridge("notes").call("Write!")).rejects.toMatchObject({ code: "refused" });
    expect(n.seen).toEqual([{ op: "write", args: { id: "a" } }]);
  });

  it("offers none from a host that declares none", async () => {
    const { h } = handlers();
    const { host } = direct(h, context);
    expect(await host.bridges()).toEqual([]);
    await expect(host.bridge("notes").call("read")).rejects.toMatchObject({ code: "unoffered" });
  });

  it("declares the bridges in the handshake and answers them over the port", async () => {
    const { parent, child, iframe } = frame();
    const n = notes();
    const { h } = handlers({ bridges: { notes: n.b } });
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    const host = connect(undefined, { window: child as unknown as Window });
    // asked before the handshake: it waits, then goes or is unoffered
    const early = host.bridge("notes").call("read", { id: "a" });
    const stray = host
      .bridge("search")
      .call("read")
      .catch((e: unknown) => e);
    expect(await early).toEqual({ op: "read", args: { id: "a" } });
    expect(await stray).toMatchObject({ code: "unoffered" });
    expect(await host.bridges()).toEqual(["notes"]);
    await expect(host.bridge("notes").call("write")).rejects.toMatchObject({ code: "refused" });
    expect(n.seen).toEqual([
      { op: "read", args: { id: "a" } },
      { op: "write", args: undefined },
    ]);
    served.close();
  });

  it("offers none over an older host's welcome, which names no bridges", async () => {
    const { parent, child } = frame();
    parent.addEventListener("message", (e) => {
      const m = e as MessageEvent;
      if ((m.data as { prx?: string }).prx !== "prx-bridge-hello") return;
      const ch = new MessageChannel();
      ch.port1.onmessage = (r) =>
        ch.port1.postMessage({ t: "res", id: r.data.id, ok: true, value: context });
      child.postMessage({ prx: "prx-bridge-welcome", v: 1, nonce: m.data.nonce }, "*", [ch.port2]);
    });
    const host = connect(undefined, { window: child as unknown as Window });
    expect(await host.bridges()).toEqual([]);
    await expect(host.bridge("notes").call("read")).rejects.toMatchObject({ code: "unoffered" });
    expect(await host.context()).toEqual(context);
  });

  it("refuses an unoffered bridge's call that comes over the port as unoffered", async () => {
    const { parent, child, iframe } = frame();
    const n = notes();
    const { h, seen } = handlers({ bridges: { notes: n.b } });
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    let welcome: { bridges?: unknown } | undefined;
    let port: MessagePort | undefined;
    child.addEventListener("message", (e) => {
      welcome = (e as MessageEvent).data;
      port = (e as MessageEvent).ports[0];
    });
    child.parent.postMessage({ prx: "prx-bridge-hello", v: 1, nonce: "n" }, hostOrigin);
    await vi.waitFor(() => expect(port).toBeDefined());
    expect(welcome?.bridges).toEqual(["notes"]);
    const answers: unknown[] = [];
    if (!port) throw new Error("no port");
    port.onmessage = (e) => answers.push(e.data);
    port.postMessage({
      t: "req",
      id: 1,
      deadline: 1000,
      req: { op: "bridge", name: "search", call: "read" },
    });
    // a name that passes the checks and names an object's own property is
    // still no bridge; one that fails them is refused
    port.postMessage({
      t: "req",
      id: 2,
      deadline: 1000,
      req: { op: "bridge", name: "constructor", call: "read" },
    });
    port.postMessage({
      t: "req",
      id: 3,
      deadline: 1000,
      req: { op: "bridge", name: "__proto__", call: "read" },
    });
    port.postMessage({
      t: "req",
      id: 4,
      deadline: 1000,
      req: { op: "bridge", name: "notes", call: "../x" },
    });
    await vi.waitFor(() => expect(answers).toHaveLength(4));
    expect(answers).toMatchObject([
      { t: "res", id: 1, ok: false, code: "unoffered" },
      { t: "res", id: 2, ok: false, code: "unoffered" },
      { t: "res", id: 3, ok: false, code: "refused" },
      { t: "res", id: 4, ok: false, code: "refused" },
    ]);
    expect(n.seen).toEqual([]);
    expect(seen.refused.filter((w) => w.includes("which the host doesn't offer"))).toHaveLength(2);
    port.close();
    served.close();
  });

  it("never sends a request its caller gave up on before the handshake", async () => {
    const { parent, child, iframe } = frame();
    const n = notes();
    const { h, seen } = handlers({ bridges: { notes: n.b } });
    const host = connect(undefined, { window: child as unknown as Window });
    const gone = new AbortController();
    const asked = [
      host.bridge("notes").call("read", { id: "late" }, { deadline: 0 }),
      host.call("files/read", { path: "late" }, { deadline: 0 }),
      host.bridge("notes").call("read", { id: "canceled" }, { signal: gone.signal }),
      host.call("files/read", { path: "canceled" }, { signal: gone.signal }),
    ].map((p) => p.catch((e: BridgeError) => e.code));
    gone.abort();
    expect(await Promise.all(asked)).toEqual(["deadline", "deadline", "canceled", "canceled"]);
    // the host starts listening only now: what waited would reach it
    const served = serve(h, context, {
      frame: iframe,
      origin: "null",
      window: parent as unknown as Window,
    });
    expect(await host.bridge("notes").call("read", { id: "now" })).toEqual({
      op: "read",
      args: { id: "now" },
    });
    expect(n.seen).toEqual([{ op: "read", args: { id: "now" } }]);
    expect(seen.calls).toEqual([]);
    served.close();
  });
});
