// The page client: one open page of a plugin, as a host serves it. Its
// transport reaches the host (requestFirst unless the host names another):
// the page renders, then patches arrive keyed by element, and each event
// gets its answer. When the plugin has a browser build, its worker takes
// the page over once it renders the same tree: tabs, filters and paging
// then run in the browser, reads come from the host as data, and writing
// actions still go to the server. When the browser can't run the page, the
// server takes it over; with the plugin's fallback off, the page says why
// and stops.
import { opsRefusal, refusal } from "./check.js";
import { requestFirst } from "./requestfirst.js";
import type {
  Answer,
  Connection,
  Outgoing,
  PageError,
  Render,
  Sink,
  Transport,
} from "./transport.js";
import { apply, firstDifference } from "./tree.js";
import type { Cells, Input, Node, Value, WorkerOut } from "./wire.js";
import {
  BrowserFailure,
  failure,
  type PluginWorker,
  pluginWorker,
  type Stage,
  type WorkerIn,
  type WorkerOptions,
} from "./worker.js";

export type ClientOptions = {
  // transport reaches the host: requestFirst({base, token}) unless set
  transport?: Transport;
  // base and token are requestFirst's, when transport isn't set: the
  // page's address on the host, and the viewer's bearer token or null
  base?: string;
  token?: () => string | null;
  // page is the plugin's name of the page, which the worker opens
  page?: string;
  props?: Record<string, string>;
  lang: string;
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
  // ended: why the host ended the page, which then stays failed; refused:
  // why it refused the last event, when it gave a code
  ended?: PageError;
  refused?: PageError;
  // reconnecting: the connection dropped after the page rendered, and the
  // page renders anew once it is back
  reconnecting?: boolean;
  // extra are the last render's fields prx doesn't read, as the host sent
  // them, such as where the plugin's own UI is served
  extra?: Record<string, unknown>;
};

// randomID is a random id; crypto.randomUUID needs a secure origin, which a
// plain http address on a LAN isn't.
function randomID(): string {
  const b = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}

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
  private readonly transport: Transport;
  private conn: Connection;
  private readonly listeners = new Set<(s: PageState) => void>();
  private gone = false;
  // rendered: the page drew once, so new props move it
  private rendered = false;
  // opened counts the connections the page opened
  private opened = 0;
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
  private readonly navs = new Set<number>();
  private readonly arrived = new Map<string, { value?: unknown; error?: string }>();
  // asked are the messages sent to the host while it held the page whose
  // answer hasn't come; the worker takes the page over only once none is
  // on its way, so no answer overwrites what changed in the browser
  private readonly asked = new Set<number>();
  // waiting is the render a takeover tries again from, once every answer
  // asked for came
  private waiting: Render | undefined;
  // handed is the first id after the worker took the page over
  private handed = 0;
  private props: Record<string, string>;
  // wanted are the props asked for, which a render on its way may not have
  private wanted: Record<string, string>;
  private next = 1;
  private fresh: ReturnType<typeof setInterval> | undefined;
  private readonly every: number;

  constructor(opts: ClientOptions) {
    this.opts = opts;
    if (!opts.transport && opts.base === undefined)
      throw new Error("PageClient needs a transport, or requestFirst's base");
    this.transport =
      opts.transport ??
      requestFirst({ base: opts.base ?? "", ...(opts.token ? { token: opts.token } : {}) });
    this.props = opts.props ?? {};
    this.wanted = this.props;
    this.every = opts.again ?? 4 * 60_000;
    this.schedule();
    this.conn = this.transport.open(this.sink(), {
      props: this.props,
      lang: opts.lang,
    });
  }

  // subscribe hears every new state; it answers its own undoing.
  subscribe(f: (s: PageState) => void): () => void {
    this.listeners.add(f);
    return () => this.listeners.delete(f);
  }

  // send sends what an element does, to the worker when it holds the page;
  // it answers the event's id, or undefined when the page is stopped or
  // ended, or its transport can't carry it now (socketFirst while the page
  // opens again).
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

  // renderAgain asks the host to render the page again from the cells it
  // holds, reading anew, as the page does every `again` milliseconds on
  // its own; a page that shows again after a while hidden, or whose
  // network came back, asks at once. The next one on its own comes
  // `again` milliseconds later. It answers the request's id, or undefined
  // when the page is stopped or ended, or its transport can't carry it
  // now (while the page opens again, which renders it anew anyway).
  renderAgain(): number | undefined {
    if (this.stopped || this.gone || this.state.ended) return undefined;
    const n = this.next++;
    if (!this.ask({ id: n, again: true })) return undefined;
    this.schedule();
    return n;
  }

  // setProps moves the open page to a new address: the worker renders it
  // there, else the host renders it and patches; a transport that can't
  // move a page (socketFirst) opens it again there.
  setProps(to: Record<string, string>) {
    this.wanted = to;
    if (
      !this.rendered ||
      this.gone ||
      this.stopped ||
      this.state.ended ||
      JSON.stringify(to) === JSON.stringify(this.props)
    )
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
    if (this.transport.moves) {
      this.out({ id: n, type: "props", props: to });
      return;
    }
    // the transport can't move the page: it opens again at the new props
    this.conn.close();
    this.rendered = false;
    this.conn = this.transport.open(this.sink(), { props: to, lang: this.opts.lang });
  }

  close() {
    this.gone = true;
    clearInterval(this.fresh);
    this.drop();
    this.conn.close();
    this.listeners.clear();
  }

  // schedule renders the page again every `again` milliseconds from now.
  private schedule() {
    clearInterval(this.fresh);
    if (this.every > 0) this.fresh = setInterval(() => this.renderAgain(), this.every);
  }

  // sink hears the connection about to open: once the page opens again
  // on another, what the old one says is dropped.
  private sink(): Sink {
    const opened = ++this.opened;
    // nothing asked on the old connection gets its answer
    this.asked.clear();
    const current = () => !this.gone && opened === this.opened;
    return {
      render: (r) => {
        if (!current()) return;
        if (this.worker) {
          this.drop();
          this.tried = false;
        }
        this.show(r);
      },
      answer: (a) => {
        if (!current()) return;
        if (a.type === "data") this.answered(a.id ?? "", a.value, a.error);
        else this.onReply(a);
      },
      failed: () => {
        if (current()) this.set({ failed: true, stale: false });
      },
      lost: (afresh) => {
        if (!current()) return;
        // no answer comes for what was sent on it
        this.asked.clear();
        this.settle();
        if (afresh) this.set({ stale: true, reconnecting: this.rendered });
        else this.tryAgain();
      },
      end: (e) => {
        if (!current()) return;
        // nothing the worker does reaches the host any more
        this.drop();
        this.asked.clear();
        this.waiting = undefined;
        this.settle();
        clearInterval(this.fresh);
        this.set({ ended: e, failed: true, stale: false, going: false, reconnecting: false });
      },
    };
  }

  private set(p: Partial<PageState>) {
    this.state = { ...this.state, ...p };
    for (const f of this.listeners) f(this.state);
  }

  private headers(): Record<string, string> {
    return this.conn.headers?.() ?? {};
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
    this.conn.close();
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
  // it the page once it renders the same tree, and no answer the host
  // owes is on its way. again: it tries again after the page moved on,
  // from a render whose reads may be old, so a tree that differs leaves
  // the page on the server until the next render.
  private async takeOver(r: Render, again = false) {
    const opts = this.opts.worker;
    const page = this.opts.page;
    if (
      !opts ||
      !this.transport.worker ||
      page === undefined ||
      !r.wasm ||
      !r.env ||
      this.worker ||
      this.tried ||
      this.gaveUp
    )
      return;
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
    if (this.asked.size) {
      w.release(this.workerPage);
      this.wait(r);
      return;
    }
    const now = this.state.tree;
    const had = this.state.cells;
    let o: WorkerOut;
    try {
      o = await w.call({
        op: "start",
        page_id: this.workerPage,
        page,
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
    if (this.gone || this.gaveUp || !now) {
      w.release(this.workerPage);
      this.tried = false;
      return;
    }
    if (this.state.tree !== now || this.state.cells !== had || this.asked.size) {
      // the page moved on meanwhile, or an answer is on its way
      w.release(this.workerPage);
      this.wait(r);
      return;
    }
    const differs =
      JSON.stringify(o.tree) === JSON.stringify(now) ? undefined : firstDifference(now, o.tree);
    if (differs) {
      w.release(this.workerPage);
      if (again) {
        this.tried = false;
        this.log("takeover skipped", { page, at: differs });
        return;
      }
      this.fail(new BrowserFailure("mismatch", `the first difference is at ${differs}`), false);
      return;
    }
    this.worker = w;
    this.handed = this.next;
    w.listen(
      this.workerPage,
      (pushed) => this.fromWorker(pushed),
      (e) => this.fail(e, true),
    );
    this.fromWorker({ ...o, tree: undefined });
    this.set({ local: true });
    this.log("takeover", { page });
  }

  // wait tries the takeover again from r once every answer asked for came.
  private wait(r: Render) {
    this.tried = false;
    this.waiting = r;
    this.log("takeover waits", { page: this.opts.page, answers: this.asked.size });
    this.tryAgain();
  }

  // tryAgain starts the waiting takeover when no answer is on its way.
  private tryAgain() {
    const r = this.waiting;
    if (!r || this.asked.size || this.worker || this.gone || this.gaveUp || this.state.ended)
      return;
    this.waiting = undefined;
    void this.takeOver(r, true);
  }

  private show(r: Render) {
    if (!this.tried && r.fallback !== undefined) this.fallback = r.fallback;
    this.rendered = true;
    this.waiting = undefined;
    this.set({
      tree: r.tree,
      cells: r.cells ?? {},
      note: r.note ?? "",
      failed: false,
      stale: false,
      notice: undefined,
      refused: undefined,
      reconnecting: false,
      extra: r.extra,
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
  private onReply(r: Answer) {
    const write = r.event !== undefined ? this.writes.get(r.event) : undefined;
    if (r.event !== undefined) this.writes.delete(r.event);
    if (r.event !== undefined) this.asked.delete(r.event);
    // the answer to what was sent before the worker held the page is older
    // than the worker's cells, which it would overwrite
    const late = r.event !== undefined && r.event < this.handed && write === undefined;
    const tree = this.state.tree;
    if (r.ops && tree) {
      if (late && this.worker) {
        this.log("late answer dropped", { event: r.event });
      } else if (this.worker) {
        const cells: Record<string, unknown> = {};
        for (const o of r.ops) if (o.op === "cell" && o.id && o.v !== undefined) cells[o.id] = o.v;
        if (Object.keys(cells).length)
          this.inWorker({ op: "cells", page_id: this.workerPage, cells });
        for (const [k, v] of Object.entries(r.data ?? {})) this.answered(k, v);
      } else {
        // a whole render brings every cell
        const whole = r.event !== undefined && this.wholes.delete(r.event);
        this.draw(apply(tree, whole ? {} : this.state.cells, r.ops));
      }
    }
    if (write && this.worker) {
      const problem = r.type === "patch" ? undefined : (r.text ?? { v: "" });
      const event = r.event;
      this.inWorker({ op: "settle", page_id: this.workerPage, action: write, problem }, () => {
        if (event) this.settle(event);
      });
      return;
    }
    if (r.event && this.navs.has(r.event)) this.set({ stale: false });
    if (r.event) this.settle(r.event);
    this.set({
      notice: r.type === "patch" ? undefined : r.text,
      refused: r.code ? { code: r.code } : undefined,
    });
    this.tryAgain();
  }

  // out sends a message through the transport. A read it doesn't carry
  // fails, so the worker asks no more for it.
  private out(m: Outgoing) {
    if (this.stopped || this.gone || this.state.ended) return;
    if (!this.ask(m) && m.type === "read" && typeof m.need === "string")
      this.answered(m.need, undefined, "unanswered");
  }

  // ask sends a message and, while the host holds the page, notes that
  // its answer is on its way; it answers whether the transport took it.
  private ask(m: Outgoing): boolean {
    if (!this.conn.send(m)) return false;
    if (!this.worker && typeof m.id === "number" && m.type !== "read") this.asked.add(m.id);
    return true;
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
    if (this.stopped || this.gone || this.state.ended) return false;
    return this.ask({ id: n, ...e });
  }
}
