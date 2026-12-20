// The transports' conformance: the same page, its events and its ends,
// against a fake host of each wire, so a host sees one PageClient whichever
// it speaks.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PageClient } from "../src/client.js";
import { requestFirst } from "../src/requestfirst.js";
import { socketFirst } from "../src/socketfirst.js";
import type { PageErrorCode } from "../src/transport.js";
import type { Node, Op, Value } from "../src/wire.js";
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

const bump: Op[] = [{ op: "cell", id: "n", v: 1 }];

// Misplaced is how a patch's seq says one was lost: it skips one, repeats
// the last, or is missing.
type Misplaced = "gap" | "repeat" | "missing";

const numbered = (last: number, how: Misplaced) =>
  how === "gap" ? { seq: last + 2 } : how === "repeat" ? { seq: last } : {};

// FakeHost is a host of one wire, as the page's client meets it.
type FakeHost = {
  open(): PageClient;
  // ready brings the page to its first render on an open socket
  ready(c: PageClient): Promise<void>;
  // events are the person's events the host got, on every socket
  events(): Record<string, unknown>[];
  patch(event: number | undefined, ops: Op[]): void;
  // misplace sends a patch numbered as one was lost before it
  misplace(event: number | undefined, ops: Op[], how: Misplaced): void;
  // holds sets the cells the host renders the page with from now on
  holds(cells: Record<string, unknown>): void;
  problem(event: number, text: Value): void;
  refuse(event: number): void;
  end(code: PageErrorCode): void;
  // drop closes the connection as a network does, and back answers the
  // page's new socket as the host does
  drop(): void;
  back(): void;
  // refuseFirst makes the host refuse the page before it opens, for why
  refuseFirst(why: PageErrorCode): void;
  // opened brings a page whose host refuses it to its end
  opened(c: PageClient): Promise<void>;
};

// agains are the renders again the page asked for, on every socket.
const agains = () =>
  FakeSocket.all.flatMap((s) => s.sent as Record<string, unknown>[]).filter((m) => m.again);

const last = () => {
  const s = FakeSocket.all.at(-1);
  if (!s) throw new Error("no socket");
  return s;
};

const closeCodes: Partial<Record<PageErrorCode, number>> = {
  signed_out: 4401,
  forbidden: 4403,
  gone: 4404,
};

// requestFirstHost answers the first render by request, then patches in
// order (seq) on the socket the token opens; it ends a page by close code.
function requestFirstHost(): FakeHost {
  let seq = 1;
  let cells: Record<string, unknown> = { n: 0 };
  let status = 200;
  let refused: PageErrorCode = "failed";
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (!url.startsWith("/x/pages/p?")) return new Response("", { status: 404 });
      if (status !== 200) return new Response("", { status });
      return Response.json({
        page: "open-1",
        seq: 1,
        tree,
        cells,
        messages: { add: "Add" },
      });
    }),
  );
  return {
    open: () =>
      new PageClient({
        base: "/x/pages/p",
        page: "p",
        props: { repo: "shop" },
        lang: "en",
        token: () => "tok",
        again: 0,
      }),
    ready: async (c) => {
      await vi.waitFor(() => expect(c.state.tree && FakeSocket.all.length).toBeTruthy());
      last().open();
    },
    events: () =>
      FakeSocket.all.flatMap((s) => s.sent as Record<string, unknown>[]).filter((m) => m.key),
    patch: (event, ops) => last().push({ type: "patch", seq: ++seq, event, ops }),
    misplace: (event, ops, how) =>
      last().push({ type: "patch", ...numbered(seq, how), event, ops }),
    holds: (c) => {
      cells = c;
    },
    problem: (event, text) => last().push({ type: "problem", seq: ++seq, event, ops: [], text }),
    refuse: (event) => last().push({ type: "refused", event, message: "no" }),
    end: (code) => last().close(closeCodes[code] ?? 1011),
    drop: () => last().close(1006),
    // a page the host no longer holds (page "") it renders anew
    back: () => {
      const s = last();
      s.open();
      if ((s.sent[0] as { page?: string }).page !== "") return;
      seq = 1;
      s.push({ type: "render", page: "open-2", seq, tree, cells, messages: { add: "Add" } });
    },
    refuseFirst: (why) => {
      status = 403;
      refused = why;
    },
    // the first request fails; the socket's close says why
    opened: async (c) => {
      await vi.waitFor(() => expect(c.state.failed && FakeSocket.all.length).toBeTruthy());
      expect(c.state.ended).toBeUndefined();
      last().close(closeCodes[refused] ?? 1011);
    },
  };
}

// socketFirstHost draws the page as its socket's first message, numbers
// its patches from the render's seq, answers events by id, and ends a page
// with an error message, then a close.
function socketFirstHost(
  probe = vi.fn(async (): Promise<PageErrorCode | undefined> => "gone"),
): FakeHost {
  let seq = 0;
  let cells: Record<string, unknown> = { n: 0 };
  const render = () => {
    seq = 3;
    last().push({
      type: "render",
      seq,
      tree,
      cells,
      messages: { add: "Add" },
      ui: { place: "frame" },
    });
  };
  return {
    open: () =>
      new PageClient({
        transport: socketFirst({ url: "/api/pages/p/live?lang=en", credentials: "cookie", probe }),
        lang: "en",
        again: 0,
      }),
    ready: async () => {
      last().open();
      render();
    },
    events: () => FakeSocket.all.flatMap((s) => s.sent as Record<string, unknown>[]),
    patch: (event, ops) =>
      last().push({
        type: "patch",
        seq: ++seq,
        ...(event !== undefined ? { id: event } : {}),
        ops,
      }),
    misplace: (event, ops, how) =>
      last().push({
        type: "patch",
        ...numbered(seq, how),
        ...(event !== undefined ? { id: event } : {}),
        ops,
      }),
    holds: (c) => {
      cells = c;
    },
    problem: (event, text) => last().push({ type: "problem", id: event, problem: text }),
    refuse: (event) =>
      last().push({ type: "refused", id: event, code: "forbidden", message: "No access." }),
    end: (code) => {
      last().push({ type: "error", code, message: "Ended." });
      last().close(1000);
    },
    drop: () => last().close(1006),
    back: () => {
      last().open();
      render();
    },
    refuseFirst: (why) => {
      probe.mockImplementation(async () => why);
    },
    opened: async () => {
      vi.useFakeTimers();
      // the host refuses each upgrade; the browser says only 1006
      for (let i = 0; i < 3; i++) {
        last().close(1006);
        await vi.advanceTimersByTimeAsync(16_000);
      }
      vi.useRealTimers();
      await tick();
    },
  };
}

beforeEach(() => {
  forgetWorkers();
  FakeSocket.all = [];
  FakeWorker.all = [];
  vi.stubGlobal("WebSocket", FakeSocket);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const hosts: [string, () => FakeHost][] = [
  ["requestFirst", requestFirstHost],
  ["socketFirst", () => socketFirstHost()],
];

describe.each(hosts)("%s", (_, make) => {
  it("draws the first render", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    expect(c.state.tree).toEqual(tree);
    expect(c.state.cells).toEqual({ n: 0 });
    expect(c.state.messages).toEqual({ add: "Add" });
    expect(c.state).toMatchObject({ failed: false, stale: false });
    expect(c.state.ended).toBeUndefined();
    c.close();
  });

  it("sends an event, shows it pending, and settles it with its patch", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    const id = c.press("root/add", "@click");
    expect(id).toBeTypeOf("number");
    expect(c.state.pressed).toEqual({ "root/add": id });
    expect(host.events().at(-1)).toEqual({ id, key: "root/add", action: "@click" });
    host.patch(id, bump);
    expect(c.state.cells).toEqual({ n: 1 });
    expect(c.state.pressed).toEqual({});
    c.close();
  });

  it("renders the page again from the host's cells when asked, and applies its patch", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    host.patch(undefined, bump);
    const id = c.renderAgain();
    expect(id).toBeTypeOf("number");
    expect(agains().at(-1)).toEqual({ id, again: true });
    host.patch(id, [{ op: "cell", id: "n", v: 5 }]);
    expect(c.state.cells).toEqual({ n: 5 });
    expect(c.state).toMatchObject({ stale: false, pressed: {} });
    expect(c.state.ended).toBeUndefined();
    c.close();
  });

  it("applies a change the host pushes", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    host.patch(undefined, bump);
    expect(c.state.cells).toEqual({ n: 1 });
    c.close();
  });

  it("says the plugin's refusal and keeps the page", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    const id = c.press("root/add", "@click") ?? 0;
    host.problem(id, { key: "full" });
    expect(c.state.notice).toEqual({ key: "full" });
    expect(c.state.pressed).toEqual({});
    expect(c.state.ended).toBeUndefined();
    host.patch(c.press("root/add", "@click"), bump);
    expect(c.state.notice).toBeUndefined();
    c.close();
  });

  it("settles an event the host refused and keeps the page", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    const id = c.press("root/add", "@click") ?? 0;
    host.refuse(id);
    expect(c.state.pressed).toEqual({});
    expect(c.state.ended).toBeUndefined();
    expect(c.state.failed).toBe(false);
    c.close();
  });

  it.each(["signed_out", "forbidden", "gone"] as const)(
    "ends the page as %s, and opens it no more",
    async (code) => {
      const host = make();
      const c = host.open();
      await host.ready(c);
      const id = c.press("root/add", "@click");
      const sockets = FakeSocket.all.length;
      host.end(code);
      expect(c.state.ended?.code).toBe(code);
      expect(c.state.failed).toBe(true);
      expect(c.state.pressed).toEqual({});
      expect(id).toBeTypeOf("number");
      expect(c.press("root/add", "@click")).toBeUndefined();
      expect(c.renderAgain()).toBeUndefined();
      await new Promise((r) => setTimeout(r, 700));
      expect(FakeSocket.all).toHaveLength(sockets);
      c.close();
    },
  );

  it("opens the page again when the connection drops", async () => {
    const host = make();
    const c = host.open();
    await host.ready(c);
    c.press("root/add", "@click");
    vi.useFakeTimers();
    const sockets = FakeSocket.all.length;
    host.drop();
    expect(c.state.pressed).toEqual({});
    await vi.advanceTimersByTimeAsync(600);
    expect(FakeSocket.all).toHaveLength(sockets + 1);
    host.back();
    expect(c.state.reconnecting).toBeFalsy();
    expect(c.state.tree).toEqual(tree);
    const id = c.press("root/add", "@click");
    expect(host.events().at(-1)).toMatchObject({ id, key: "root/add" });
    c.close();
  });

  it.each(["gap", "repeat", "missing"] as const)(
    "renders the page anew after a patch whose seq is a %s",
    async (how) => {
      const host = make();
      const c = host.open();
      await host.ready(c);
      host.patch(undefined, bump);
      expect(c.state.cells).toEqual({ n: 1 });
      const id = c.press("root/add", "@click");
      vi.useFakeTimers();
      const before = last();
      const sockets = FakeSocket.all.length;
      host.holds({ n: 7 });
      host.misplace(id, [{ op: "cell", id: "n", v: 2 }], how);
      expect(c.state.cells).toEqual({ n: 1 });
      expect(c.state.pressed).toEqual({});
      expect(before.readyState).toBe(3);
      await vi.advanceTimersByTimeAsync(600);
      expect(FakeSocket.all).toHaveLength(sockets + 1);
      host.back();
      expect(c.state).toMatchObject({ cells: { n: 7 }, stale: false });
      expect(c.state.reconnecting).toBeFalsy();
      expect(c.state.ended).toBeUndefined();
      host.patch(undefined, [{ op: "cell", id: "n", v: 8 }]);
      expect(c.state.cells).toEqual({ n: 8 });
      c.close();
    },
  );

  it.each(["signed_out", "gone"] as const)(
    "ends as %s a page the host refuses before it opens",
    async (why) => {
      const host = make();
      host.refuseFirst(why);
      const c = host.open();
      await host.opened(c);
      expect(c.state.ended?.code).toBe(why);
      expect(c.state.failed).toBe(true);
      c.close();
    },
  );
});

describe("socketFirst", () => {
  it("opens the socket at its address with nothing sent first, and keeps the render's extra", async () => {
    const host = socketFirstHost();
    const c = host.open();
    expect(last().url).toMatch(/^ws:\/\/[^/]+\/api\/pages\/p\/live\?lang=en$/);
    await host.ready(c);
    expect(last().sent).toEqual([]);
    expect(c.state.extra).toEqual({ ui: { place: "frame" } });
    c.close();
  });

  it("sends no event before the render, nor while the page opens again", async () => {
    const host = socketFirstHost();
    const c = host.open();
    last().open();
    expect(c.send("root/add", "@click")).toBeUndefined();
    last().push({ type: "render", tree, cells: {} });
    expect(c.send("root/add", "@click")).toBeTypeOf("number");
    host.drop();
    expect(c.state.reconnecting).toBe(true);
    expect(c.state.stale).toBe(true);
    expect(c.send("root/add", "@click")).toBeUndefined();
    c.close();
  });

  it("says the host's refusal by its code", async () => {
    const host = socketFirstHost();
    const c = host.open();
    await host.ready(c);
    host.refuse(c.press("root/add", "@click") ?? 0);
    expect(c.state.refused).toEqual({ code: "forbidden" });
    expect(c.state.notice).toBeUndefined();
    host.patch(c.press("root/add", "@click"), bump);
    expect(c.state.refused).toBeUndefined();
    c.close();
  });

  it("reads a code it doesn't know as failed, with the host's words for a log", async () => {
    const host = socketFirstHost();
    const c = host.open();
    await host.ready(c);
    last().push({ type: "error", code: "melted", message: "The plugin stopped." });
    expect(c.state.ended).toEqual({ code: "failed", message: "The plugin stopped." });
    c.close();
  });

  it("renders again on its own, and sends the render again alone", async () => {
    const host = socketFirstHost();
    const c = new PageClient({
      transport: socketFirst({ url: "/live", credentials: "cookie" }),
      lang: "en",
      again: 5,
    });
    await host.ready(c);
    await new Promise((r) => setTimeout(r, 30));
    const sent = last().sent as Record<string, unknown>[];
    expect(sent.length).toBeGreaterThan(0);
    for (const m of sent) expect(m).toEqual({ id: expect.any(Number), again: true });
    c.close();
  });

  it("carries events and renders again, not the client's own messages", () => {
    const sink = { render: vi.fn(), answer: vi.fn(), failed: vi.fn(), lost: vi.fn(), end: vi.fn() };
    const conn = socketFirst({ url: "/live", credentials: "cookie" }).open(sink, {
      props: {},
      lang: "en",
    });
    last().open();
    expect(conn.send({ id: 1, again: true })).toBe(false);
    last().push({ type: "render", tree, cells: {} });
    expect(conn.send({ id: 2, again: true, whole: true })).toBe(true);
    expect(conn.send({ id: 3, key: "root/add", action: "@click" })).toBe(true);
    expect(conn.send({ type: "cells", cells: { n: 1 } })).toBe(false);
    expect(conn.send({ id: 4, type: "read", read: "r", args: [], need: "x" })).toBe(false);
    expect(conn.send({ id: 5, type: "props", props: { repo: "docs" } })).toBe(false);
    expect(conn.send({ again: true })).toBe(false);
    expect(last().sent).toEqual([
      { id: 2, again: true },
      { id: 3, key: "root/add", action: "@click" },
    ]);
    conn.close();
  });

  it("asks for no render again while the page opens again", async () => {
    const host = socketFirstHost();
    const c = host.open();
    await host.ready(c);
    host.drop();
    expect(c.renderAgain()).toBeUndefined();
    expect(agains()).toEqual([]);
    c.close();
  });

  it("renders anew when a render again's answer lost a patch", async () => {
    const host = socketFirstHost();
    const c = host.open();
    await host.ready(c);
    const id = c.renderAgain();
    host.misplace(id, bump, "gap");
    expect(c.state.cells).toEqual({ n: 0 });
    expect(c.state).toMatchObject({ stale: true, reconnecting: true });
    c.close();
  });

  it("asks on its own again a full while after it was asked", async () => {
    vi.useFakeTimers();
    const host = socketFirstHost();
    const c = new PageClient({
      transport: socketFirst({ url: "/live", credentials: "cookie" }),
      lang: "en",
      again: 1000,
    });
    await host.ready(c);
    await vi.advanceTimersByTimeAsync(900);
    expect(agains()).toHaveLength(0);
    c.renderAgain();
    await vi.advanceTimersByTimeAsync(900);
    expect(agains()).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(200);
    expect(agains()).toHaveLength(2);
    c.close();
    await vi.advanceTimersByTimeAsync(2000);
    expect(agains()).toHaveLength(2);
  });

  it("opens the page again at new props, at the address they make", async () => {
    const c = new PageClient({
      transport: socketFirst({
        url: ({ props, lang }) => `/live?${new URLSearchParams({ ...props, lang })}`,
        credentials: "cookie",
      }),
      props: { repo: "shop" },
      lang: "en",
      again: 0,
    });
    const first = last();
    first.open();
    first.push({ type: "render", tree, cells: { n: 0 } });
    expect(first.url).toMatch(/\/live\?repo=shop&lang=en$/);
    c.setProps({ repo: "docs" });
    expect(c.state.going).toBe(true);
    expect(first.readyState).toBe(3);
    const next = last();
    expect(next.url).toMatch(/\/live\?repo=docs&lang=en$/);
    // the old socket's words are no longer the page's
    first.push({ type: "patch", ops: bump });
    expect(c.state.cells).toEqual({ n: 0 });
    next.open();
    next.push({ type: "render", tree, cells: { n: 7 } });
    expect(c.state).toMatchObject({ going: false, stale: false, cells: { n: 7 } });
    c.close();
  });

  it("lets no worker take the page over, as it carries no reads", async () => {
    const { f, calls } = fakeFetch({
      "/b/": () => new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0]),
    });
    vi.stubGlobal("fetch", f);
    vi.stubGlobal("Worker", FakeWorker);
    FakeWorker.onPost = (w, m) => {
      if (m.module) w.answer({ ready: true });
      else if (typeof m.call === "string") w.answer({ id: m.id, out: JSON.stringify({ tree }) });
    };
    const c = new PageClient({
      transport: socketFirst({ url: "/live", credentials: "cookie" }),
      page: "p",
      lang: "en",
      again: 0,
      worker: { script: "/prx-worker.js" },
    });
    last().open();
    last().push({ type: "render", tree, cells: {}, wasm: "/b/p.wasm", env: {} });
    for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 5));
    expect(calls).toEqual([]);
    expect(FakeWorker.all).toEqual([]);
    expect(c.state.local).toBe(false);
    c.close();
    FakeWorker.onPost = () => {};
  });

  it("keeps opening again with no probe", async () => {
    vi.useFakeTimers();
    const c = new PageClient({
      transport: socketFirst({ url: "/live", credentials: "cookie", tries: 1 }),
      lang: "en",
      again: 0,
    });
    for (let i = 0; i < 5; i++) {
      last().close(1006);
      await vi.advanceTimersByTimeAsync(16_000);
    }
    expect(c.state.ended).toBeUndefined();
    expect(FakeSocket.all).toHaveLength(6);
    c.close();
  });

  it("keeps a rendered page opening again while the probe can't tell", async () => {
    const probe = vi.fn(async (): Promise<PageErrorCode | undefined> => {
      throw new TypeError("Failed to fetch");
    });
    const host = socketFirstHost(probe);
    const c = host.open();
    await host.ready(c);
    vi.useFakeTimers();
    host.drop();
    for (let i = 0; i < 3; i++) {
      await vi.advanceTimersByTimeAsync(16_000);
      last().close(1006);
    }
    await vi.advanceTimersByTimeAsync(0);
    expect(probe).toHaveBeenCalledTimes(1);
    expect(c.state.ended).toBeUndefined();
    expect(c.state.reconnecting).toBe(true);
    // undefined can't tell either
    probe.mockImplementation(async () => undefined);
    for (let i = 0; i < 3; i++) {
      await vi.advanceTimersByTimeAsync(16_000);
      last().close(1006);
    }
    await vi.advanceTimersByTimeAsync(0);
    expect(probe).toHaveBeenCalledTimes(2);
    expect(c.state.ended).toBeUndefined();
    await vi.advanceTimersByTimeAsync(16_000);
    host.back();
    expect(c.state).toMatchObject({ reconnecting: false, stale: false, tree });
    c.close();
  });

  it("counts from 0 after a render with no seq, and checks a problem's ops", async () => {
    const c = new PageClient({
      transport: socketFirst({ url: "/live", credentials: "cookie" }),
      lang: "en",
      again: 0,
    });
    last().open();
    last().push({ type: "render", tree, cells: { n: 0 } });
    last().push({ type: "patch", seq: 1, ops: bump });
    expect(c.state.cells).toEqual({ n: 1 });
    // the plugin's refusal with no ops needs no seq
    last().push({ type: "problem", problem: { key: "full" } });
    expect(c.state.notice).toEqual({ key: "full" });
    expect(last().readyState).toBe(1);
    // a refusal may carry the next seq
    last().push({ type: "refused", seq: 2, id: 1, code: "forbidden" });
    last().push({ type: "patch", seq: 3, ops: [{ op: "cell", id: "n", v: 3 }] });
    expect(c.state.cells).toEqual({ n: 3 });
    // with ops, a problem needs one
    last().push({ type: "problem", problem: { key: "full" }, ops: bump });
    expect(last().readyState).toBe(3);
    expect(c.state).toMatchObject({ stale: true, reconnecting: true });
    c.close();
  });

  it("hears nothing more from a socket that lost a patch, and sends nothing on it", async () => {
    const host = socketFirstHost();
    const c = host.open();
    await host.ready(c);
    const lost = last();
    // a real socket still brings what it had before it closes
    lost.close = function (this: FakeSocket) {
      this.readyState = 2;
    };
    host.misplace(undefined, bump, "gap");
    expect(c.send("root/add", "@click")).toBeUndefined();
    lost.push({ type: "patch", seq: 4, ops: bump });
    lost.push({ type: "refused", id: 1, code: "forbidden" });
    lost.push({ type: "problem", problem: { key: "full" } });
    expect(c.state.cells).toEqual({ n: 0 });
    expect(c.state.notice).toBeUndefined();
    expect(c.state.refused).toBeUndefined();
    expect(lost.sent).toEqual([]);
    c.close();
  });

  it("reads a probe's code it doesn't know as failed", async () => {
    const host = socketFirstHost(vi.fn(async () => "melted" as PageErrorCode));
    const c = host.open();
    await host.opened(c);
    expect(c.state.ended).toEqual({ code: "failed" });
    c.close();
  });
});

describe("requestFirst", () => {
  it("ends the page on an error message too", async () => {
    const host = requestFirstHost();
    const c = new PageClient({
      transport: requestFirst({ base: "/x/pages/p" }),
      lang: "en",
      again: 0,
    });
    await host.ready(c);
    last().push({ type: "error", code: "gone" });
    expect(c.state.ended).toEqual({ code: "gone" });
    c.close();
  });

  it("reads a refusal's code it doesn't know as failed", async () => {
    const host = requestFirstHost();
    const c = host.open();
    await host.ready(c);
    last().push({ type: "refused", event: c.press("root/add", "@click"), code: "melted" });
    expect(c.state.refused).toEqual({ code: "failed" });
    c.close();
  });

  it("renders anew after a problem with ops and no seq", async () => {
    const host = requestFirstHost();
    const c = host.open();
    await host.ready(c);
    vi.useFakeTimers();
    last().push({
      type: "problem",
      event: c.press("root/add", "@click"),
      ops: bump,
      message: "no",
    });
    expect(c.state.cells).toEqual({ n: 0 });
    expect(last().readyState).toBe(3);
    await vi.advanceTimersByTimeAsync(600);
    host.back();
    expect(last().sent[0]).toMatchObject({ page: "" });
    expect(c.state.cells).toEqual({ n: 0 });
    c.close();
  });

  it("renders anew by request, with live updates off, after a patch with no seq", async () => {
    let n = 0;
    const gets: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          const { id } = JSON.parse(String(init.body)) as { id: number };
          return Response.json({ type: "patch", event: id, ops: bump });
        }
        gets.push(url);
        n++;
        return Response.json({
          page: `open-${n}`,
          seq: 1,
          tree,
          cells: { n: n * 10 },
          live: false,
        });
      }),
    );
    const c = new PageClient({
      transport: requestFirst({ base: "/x/pages/p" }),
      lang: "en",
      again: 0,
    });
    await vi.waitFor(() => expect(c.state.cells).toEqual({ n: 10 }));
    c.press("root/add", "@click");
    await vi.waitFor(() => expect(c.state.cells).toEqual({ n: 20 }));
    expect(gets).toHaveLength(2);
    expect(c.state).toMatchObject({ pressed: {}, stale: false });
    expect(FakeSocket.all).toEqual([]);
    c.close();
  });

  it("keeps the events sent while the socket opens again, for the new one", async () => {
    const host = requestFirstHost();
    const c = host.open();
    await host.ready(c);
    vi.useFakeTimers();
    host.drop();
    const id = c.send("root/add", "@click");
    expect(id).toBeTypeOf("number");
    await vi.advanceTimersByTimeAsync(600);
    host.back();
    expect(last().sent).toEqual([
      { token: "tok", page: "open-1", lang: "en", props: { repo: "shop" } },
      { id, key: "root/add", action: "@click" },
    ]);
    c.close();
  });
});
