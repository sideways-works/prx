// The page socket: one open page of a plugin, as a host serves it. The
// first render comes from a request, then patches over a WebSocket, keyed
// by element; with live updates off, events go as plain requests. A lost
// connection renders the page again from scratch. When the plugin has a
// browser build, its worker takes the page over once it renders the same
// tree: tabs, filters and paging then run in the browser, reads come from
// the host as data, and writing actions still go to the server. When the
// browser can't run the page, the server takes it over; with the
// plugin's fallback off, the page says why and stops.
import { opsRefusal, refusal } from "./check.js";
import { apply, firstDifference } from "./tree.js";
import type { Cells, Input, Node, Rendered, Reply, Value, WorkerOut } from "./wire.js";
import {
  BrowserFailure,
  failure,
  type PluginWorker,
  pluginWorker,
  type Stage,
  type WorkerIn,
  type WorkerOptions,
} from "./worker.js";

// The host's routes, under a page's address (base):
//   GET  base?<props>&lang=<lang>  renders the page from scratch: Rendered
//   POST base/events               a message as a request: Reply
//   WS   base/live                 the page socket: its first message is
//                                  {token, page, lang, props}; then
//                                  messages one way and Rendered or Reply
//                                  the other
export type ClientOptions = {
  // base is the page's address on the host
  base: string;
  // page is the plugin's name of the page, which the worker opens
  page: string;
  props: Record<string, string>;
  lang: string;
  // token is the viewer's bearer token for the host, or null
  token?: () => string | null;
  // worker is where the host serves the worker; without it the page runs
  // on the server alone
  worker?: WorkerOptions;
  // again is how often an open page renders again from its state, so what
  // it read stays fresh, in milliseconds; 0 never
  again?: number;
  log?: (what: string, detail?: Record<string, unknown>) => void;
};

// Broken is why the browser stopped running a page whose fallback is off:
// at its start, or later, once it ran.
export type Broken = { stage: Stage; detail: string; later: boolean };

// PageState is what a renderer draws: the tree and cells, the words, what
// the page says, and how its events stand.
export type PageState = {
  tree?: Node;
  cells: Cells;
  // messages are the plugin's words in the page's language, once known
  messages?: Record<string, unknown>;
  notice?: Value;
  note: string;
  // failed: the page didn't render; broken: the browser stopped it
  failed: boolean;
  broken?: Broken;
  // stale: a new address renders and all but the controls wait; going:
  // its render is on its way
  stale: boolean;
  going: boolean;
  // local: the plugin's worker holds the page
  local: boolean;
  // pressed are the elements whose event waits for its reply; chosen,
  // the choices shown before their patch, by element key
  pressed: Record<string, number>;
  chosen: Record<string, { id: number; value: string }>;
};

type Outgoing = Record<string, unknown> & { id?: number };

// randomID is a random id; crypto.randomUUID needs a secure origin, which a
// plain http address on a LAN isn't.
function randomID(): string {
  const b = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}

// The socket's close codes that end the page: no access, or no page.
const final = new Set([4401, 4403, 4404]);

export class PageClient {
  state: PageState = {
    cells: {},
    note: "",
    failed: false,
    stale: true,
    going: false,
    local: false,
    pressed: {},
    chosen: {},
  };

  private readonly opts: ClientOptions;
  private readonly listeners = new Set<(s: PageState) => void>();
  private gone = false;
  private id = "";
  private seq = 0;
  private wait = 500;
  private live = true;
  private ws: WebSocket | null = null;
  private worker: PluginWorker | null = null;
  private readonly workerPage = randomID();
  private readonly writes = new Map<number, string>();
  private queue: Promise<void> = Promise.resolve();
  private fallback = true;
  private tried = false;
  private gaveUp = false;
  private stopped = false;
  private readonly wholes = new Set<number>();
  private readonly moving = new Set<number>();
  private readonly unsent: Outgoing[] = [];
  private readonly navs = new Set<number>();
  private readonly arrived = new Map<string, { value?: unknown; error?: string }>();
  private props: Record<string, string>;
  // wanted are the props asked for, which a render on its way may not have
  private wanted: Record<string, string>;
  private next = 1;
  private fresh: ReturnType<typeof setInterval> | undefined;

  constructor(opts: ClientOptions) {
    this.opts = opts;
    this.props = opts.props;
    this.wanted = opts.props;
    const again = opts.again ?? 4 * 60_000;
    if (again > 0)
      this.fresh = setInterval(() => this.out({ id: this.next++, again: true }), again);
    void this.open();
  }

  // subscribe hears every new state; it answers its own undoing.
  subscribe(f: (s: PageState) => void): () => void {
    this.listeners.add(f);
    return () => this.listeners.delete(f);
  }

  // send sends what an element does, to the worker when it holds the page;
  // it answers the event's id, or undefined when the page is stopped.
  send(key: string, action: string, value?: string, values?: Record<string, string>) {
    const n = this.next++;
    return this.event(n, { key, action, value, values }) ? n : undefined;
  }

  // press sends an event and marks its element pending until its reply.
  press(key: string, action: string, value?: string, values?: Record<string, string>) {
    const id = this.send(key, action, value, values);
    if (id !== undefined) this.set({ pressed: { ...this.state.pressed, [key]: id } });
    return id;
  }

  // choose sends a choice and shows it at once, until its reply.
  choose(key: string, action: string, value: string) {
    const id = this.send(key, action, value);
    if (id !== undefined) this.set({ chosen: { ...this.state.chosen, [key]: { id, value } } });
    return id;
  }

  // setProps moves the open page to a new address: the worker renders it
  // there, else the host renders it and patches.
  setProps(to: Record<string, string>) {
    this.wanted = to;
    if (!this.id || this.gone || this.stopped || JSON.stringify(to) === JSON.stringify(this.props))
      return;
    this.props = to;
    const n = this.next++;
    this.navs.add(n);
    this.set({ going: true });
    if (this.worker) {
      this.out({ type: "props", props: to, local: true });
      this.inWorker({ op: "props", page_id: this.workerPage, env: { props: to } }, undefined, n);
      return;
    }
    this.set({ stale: true });
    this.out({ id: n, type: "props", props: to });
  }

  close() {
    this.gone = true;
    clearInterval(this.fresh);
    this.drop();
    this.ws?.close();
    this.ws = null;
    this.listeners.clear();
  }

  private set(p: Partial<PageState>) {
    this.state = { ...this.state, ...p };
    for (const f of this.listeners) f(this.state);
  }

  private headers(): Record<string, string> {
    const t = this.opts.token?.();
    return t ? { Authorization: `Bearer ${t}` } : {};
  }

  private log(what: string, detail?: Record<string, unknown>) {
    this.opts.log?.(what, detail);
  }

  // settle ends what showed before an event's reply, or every event's.
  private settle(event?: number) {
    const keep = <T>(m: Record<string, T>, idOf: (v: T) => number) =>
      Object.fromEntries(
        Object.entries(m).filter(([, v]) => event !== undefined && idOf(v) !== event),
      );
    if (event === undefined) this.navs.clear();
    else this.navs.delete(event);
    this.set({
      chosen: keep(this.state.chosen, (v) => v.id),
      pressed: keep(this.state.pressed, (v) => v),
      ...(this.navs.size === 0 ? { going: false } : {}),
    });
  }

  private draw(s: { tree: Node; cells: Cells }) {
    this.set(s);
  }

  // inWorker runs a step in the worker, one at a time, in order.
  private inWorker(
    msg: WorkerIn | (() => WorkerIn),
    then?: (o: WorkerOut) => void,
    event?: number,
  ) {
    const w = this.worker;
    if (!w) return;
    this.queue = this.queue.then(() =>
      w.call(typeof msg === "function" ? msg() : msg).then(
        (o) => {
          this.fromWorker(o, event);
          then?.(o);
        },
        (e) => this.fail(failure("died", e), true),
      ),
    );
  }

  // answered hands the worker a read's answer: those that arrive while it
  // is busy go together, in one render.
  private answered(id: string, value?: unknown, error?: string) {
    if (!this.worker) return;
    const due = this.arrived.size === 0;
    this.arrived.set(id, { value, error });
    if (!due) return;
    this.inWorker(() => {
      const data: Record<string, unknown> = {};
      const errors: Record<string, string> = {};
      for (const [k, a] of this.arrived) {
        if (a.error) errors[k] = a.error;
        else data[k] = a.value;
      }
      this.arrived.clear();
      return { op: "data", page_id: this.workerPage, data, data_errors: errors };
    });
  }

  // fail leaves the browser's runtime, once: with the fallback on, the
  // server takes the page over, and draws it whole again if the worker
  // drew it; otherwise the page says why and stops.
  private fail(e: BrowserFailure, later: boolean) {
    if (this.gone || this.gaveUp) return;
    this.gaveUp = true;
    const held = this.worker !== null;
    this.drop();
    this.settle();
    const detail = e.detail.slice(0, 300);
    this.log("browser failed", { stage: e.stage, reason: detail, fallback: this.fallback });
    if (this.fallback) {
      if (held) {
        const n = this.next++;
        this.wholes.add(n);
        this.out({ id: n, again: true, whole: true });
      }
      return;
    }
    this.stopped = true;
    this.ws?.close();
    clearInterval(this.fresh);
    this.set({ broken: { stage: e.stage, detail, later } });
  }

  // fromWorker shows what the worker answered and sends on what it can't
  // do itself: its reads, its changed cells, a writing event.
  private fromWorker(o: WorkerOut, event?: number) {
    if (o.error) {
      this.fail(new BrowserFailure("died", o.error), true);
      return;
    }
    // the worker's patch is the plugin's: one the host wouldn't keep
    // leaves the browser, as any failure of it does
    const bad = opsRefusal(o.ops ?? []) ?? (o.tree ? refusal(o.tree) : undefined);
    if (bad) {
      this.fail(new BrowserFailure("died", `the worker's patch: ${bad}`), true);
      return;
    }
    const s = this.state;
    if (o.ops?.length && s.tree) this.draw(apply(s.tree, s.cells, o.ops));
    // a change whose reads are on their way keeps its control's choice;
    // the patch that completes it settles every one waiting
    if (o.pending) {
      if (event !== undefined) this.moving.add(event);
    } else {
      for (const m of this.moving) this.settle(m);
      this.moving.clear();
    }
    if (o.cells && Object.keys(o.cells).length) this.out({ type: "cells", cells: o.cells });
    for (const n of o.needs ?? [])
      this.out({ id: this.next++, type: "read", read: n.read, args: n.args, need: n.id });
    if (o.problem) this.set({ notice: o.problem });
    if (event === undefined) return;
    if (o.send) {
      this.writes.set(event, o.send.action);
      this.out({ id: event, ...o.send });
      return;
    }
    if (o.pending) return;
    this.settle(event);
    if (!o.problem) this.set({ notice: undefined });
  }

  private drop() {
    this.worker?.release(this.workerPage);
    this.worker = null;
    this.arrived.clear();
    if (this.state.local) this.set({ local: false });
  }

  // takeOver starts the plugin's worker on the server's render and hands
  // it the page once it renders the same tree.
  private async takeOver(r: Rendered) {
    const opts = this.opts.worker;
    if (!opts || !r.wasm || !r.env || this.worker || this.tried || this.gaveUp) return;
    this.tried = true;
    let w: PluginWorker;
    try {
      w = await pluginWorker(r.wasm, { ...opts, headers: () => this.headers() });
    } catch (e) {
      this.fail(failure("worker", e), false);
      return;
    }
    if (this.gone || this.gaveUp) {
      w.release(this.workerPage);
      return;
    }
    const now = this.state.tree;
    let o: WorkerOut;
    try {
      o = await w.call({
        op: "start",
        page_id: this.workerPage,
        page: this.opts.page,
        env: r.env,
        cells: this.state.cells,
        data: r.data ?? {},
        data_errors: r.data_errors ?? {},
      });
    } catch (e) {
      w.release(this.workerPage);
      this.fail(failure("died", e), false);
      return;
    }
    if (this.gone || !now || this.state.tree !== now) {
      // the page moved on meanwhile: the next render tries again
      w.release(this.workerPage);
      this.tried = false;
      return;
    }
    const differs =
      JSON.stringify(o.tree) === JSON.stringify(now) ? undefined : firstDifference(now, o.tree);
    if (differs) {
      w.release(this.workerPage);
      this.fail(new BrowserFailure("mismatch", `the first difference is at ${differs}`), false);
      return;
    }
    this.worker = w;
    w.listen(
      this.workerPage,
      (pushed) => this.fromWorker(pushed),
      (e) => this.fail(e, true),
    );
    this.fromWorker({ ...o, tree: undefined });
    this.set({ local: true });
    this.log("takeover", { page: this.opts.page });
  }

  private show(r: Rendered) {
    if (!this.tried && r.fallback !== undefined) this.fallback = r.fallback;
    this.id = r.page;
    this.seq = r.seq;
    this.live = r.live !== false;
    this.set({
      tree: r.tree,
      cells: r.cells ?? {},
      note: r.note ?? "",
      failed: false,
      stale: false,
      ...(r.messages ? { messages: r.messages } : {}),
    });
    this.settle();
    void this.takeOver(r);
    // the address moved on while the page rendered
    this.setProps(this.wanted);
  }

  // onReply takes the host's answer to a message, or a patch it pushed: in
  // the worker's hands, the server's cells and reads go to the worker,
  // which renders; otherwise the patch applies here.
  private onReply(r: Reply) {
    if (r.type === "data") {
      this.answered(r.id ?? "", r.value, r.error);
      return;
    }
    const write = r.event !== undefined ? this.writes.get(r.event) : undefined;
    if (r.event !== undefined) this.writes.delete(r.event);
    if (r.seq) {
      // a patch out of order means one was lost: render from scratch
      if (r.seq !== this.seq + 1 || !this.state.tree) {
        this.id = "";
        this.ws?.close();
        return;
      }
      this.seq = r.seq;
      if (this.worker) {
        const cells: Record<string, unknown> = {};
        for (const o of r.ops ?? [])
          if (o.op === "cell" && o.id && o.v !== undefined) cells[o.id] = o.v;
        if (Object.keys(cells).length)
          this.inWorker({ op: "cells", page_id: this.workerPage, cells });
        for (const [k, v] of Object.entries(r.data ?? {})) this.answered(k, v);
      } else {
        // a whole render brings every cell
        const whole = r.event !== undefined && this.wholes.delete(r.event);
        this.draw(apply(this.state.tree, whole ? {} : this.state.cells, r.ops ?? []));
      }
    }
    if (write && this.worker) {
      const problem = r.type === "patch" ? undefined : (r.text ?? { v: r.message ?? "" });
      const event = r.event;
      this.inWorker({ op: "settle", page_id: this.workerPage, action: write, problem }, () => {
        if (event) this.settle(event);
      });
      return;
    }
    if (r.event && this.navs.has(r.event)) this.set({ stale: false });
    if (r.event) this.settle(r.event);
    this.set({ notice: r.type === "patch" ? undefined : (r.text ?? { v: r.message ?? "" }) });
  }

  // out sends a message over the socket, or, with live updates off, as a
  // request whose answer is the reply. A read always goes as a request:
  // its answer is data, never a patch, so it keeps no order with the
  // socket's.
  private out(m: Outgoing) {
    if (this.stopped || this.gone) return;
    if (!this.live || m.type === "read") {
      const { need, ...msg } = m;
      void fetch(`${this.opts.base}/events`, {
        method: "POST",
        headers: { "Content-Type": "application/json", ...this.headers() },
        body: JSON.stringify({ ...msg, page: this.id }),
      })
        .then((res) => (res.ok ? (res.json() as Promise<Reply>) : null))
        .catch(() => null)
        .then((r) => {
          // a read with no answer fails, so the worker asks no more for it
          if (!r && typeof need === "string" && !this.gone)
            this.answered(need, undefined, "unanswered");
          if (r && !this.gone && (r.type !== "patch" || r.seq || r.event)) this.onReply(r);
        });
      return;
    }
    if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify(m));
    // a socket on its way, or coming back, takes it once open
    else if (this.unsent.push(m) > 100) this.unsent.shift();
  }

  // event sends a person's event: to the worker when it holds the page.
  private event(n: number, e: Input): boolean {
    const w = this.worker;
    if (w) {
      this.queue = this.queue.then(() =>
        w.call({ op: "event", page_id: this.workerPage, event: e }).then(
          (o) => this.fromWorker(o, n),
          (err) => {
            this.fail(failure("died", err), true);
            if (this.fallback) this.out({ id: n, ...e });
          },
        ),
      );
      return true;
    }
    if (this.stopped) return false;
    this.out({ id: n, ...e });
    return true;
  }

  private connect() {
    if (this.gone || !this.live || this.stopped) return;
    const u = new URL(`${this.opts.base}/live`, location.href);
    u.protocol = u.protocol === "https:" ? "wss:" : "ws:";
    const sock = new WebSocket(u.href);
    this.ws = sock;
    sock.onopen = () => {
      this.wait = 500;
      sock.send(
        JSON.stringify({
          token: this.opts.token?.() ?? null,
          page: this.id,
          lang: this.opts.lang,
          props: this.props,
        }),
      );
      for (const m of this.unsent.splice(0)) sock.send(JSON.stringify(m));
    };
    sock.onmessage = (m) => {
      const msg = JSON.parse(String(m.data)) as Rendered | Reply;
      if (msg.type === "render") {
        if (this.worker) {
          this.drop();
          this.tried = false;
        }
        this.show(msg as Rendered);
        return;
      }
      this.onReply(msg as Reply);
    };
    sock.onclose = (e) => {
      if (this.ws === sock) this.ws = null;
      // no reply comes for what was sent on it
      if (this.gone) return;
      this.settle();
      if (final.has(e.code)) {
        this.set({ failed: true });
        return;
      }
      setTimeout(() => this.connect(), this.wait);
      this.wait = Math.min(this.wait * 2, 15_000);
    };
  }

  private async open() {
    const q = new URLSearchParams({ ...this.props, lang: this.opts.lang });
    try {
      const r = await fetch(`${this.opts.base}?${q}`, { headers: this.headers() });
      if (this.gone) return;
      if (!r.ok) throw new Error(String(r.status));
      this.show((await r.json()) as Rendered);
    } catch {
      if (!this.gone) this.set({ failed: true, stale: false });
    }
    this.connect();
  }
}
