// The host's side of the bridge: it answers a plugin's UI with the host's
// own fetch, auth and look. A framed UI reaches it over a MessagePort the
// host hands the frame once the frame said hello from the expected origin;
// a trusted UI in the page reaches the same handlers directly. Either way
// every request is checked here, since the UI is the plugin's own code.
import {
  BridgeError,
  bridgesRefusal,
  type Code,
  type Context,
  contextRefusal,
  type Down,
  type Emits,
  hello,
  isObject,
  maxDeadline,
  type Request,
  requestRefusal,
  type Tone,
  type Up,
  upRefusal,
  version,
  welcome,
} from "./wire.js";

// BridgeHandler answers the calls of one named bridge: op is the call's
// name and args what the UI sent with it. The host makes each call as
// the viewer, checking on every call that the plugin was granted what
// the call needs and that the viewer may make it, so a bridge never
// reaches past what the plugin declared and was granted. A refusal
// throws BridgeError with code "refused".
export type BridgeHandler = (op: string, args: unknown, signal: AbortSignal) => Promise<unknown>;

// Handlers are what the host does for a plugin's UI. Each gets a signal
// that aborts when the UI cancels the request, its deadline passes or the
// bridge closes.
export type Handlers = {
  // call proxies route, relative to the plugin's own routes, with the
  // viewer's identity the host adds; the UI never holds a credential
  call(route: string, body: unknown, signal: AbortSignal): Promise<unknown>;
  // subscribe pushes the topic's data until signal aborts; a host without
  // topics leaves it out, and every subscription is refused
  subscribe?(
    topic: string,
    push: (data: unknown) => void,
    signal: AbortSignal,
  ): void | Promise<void>;
  // navigate takes the viewer to href, already checked: a path in the app
  // or an http(s) address
  navigate(href: string): void | Promise<void>;
  toast?(message: string, tone: Tone): void;
  confirm?(message: string, signal: AbortSignal): Promise<boolean>;
  // event hears an event of the plugin's own element, such as change
  event?(name: string, value: unknown): void | Promise<void>;
  // emit hears what the UI tells without waiting: height, shows, dirty, title
  emit?<K extends keyof Emits>(name: K, value: Emits[K]): void;
  // refused hears what the bridge dropped and why, for the host's log
  refused?(why: string): void;
  // bridges are the named bridges the host offers this UI, by name; the
  // handshake declares their names, and a call of any other is
  // "unoffered"
  bridges?: Record<string, BridgeHandler>;
};

// Answer is one request's answer, as a port carries it.
type Answer = { ok: true; value: unknown } | { ok: false; code: Code; message: string };

const fail = (e: unknown): Answer =>
  e instanceof BridgeError
    ? { ok: false, code: e.code, message: e.message }
    : { ok: false, code: "failed", message: e instanceof Error ? e.message : String(e) };

// Session answers one UI: its requests, its subscriptions and its emits.
// It holds no window or port, so the direct and the framed UI share it.
export class Session {
  private context: Context;
  private readonly open = new Map<number, AbortController>();
  private readonly listeners = new Set<(c: Context) => void>();
  // bridges are those offered when the session began: the handshake
  // declared them, so the set never changes after
  private readonly bridges: Map<string, BridgeHandler>;
  private closed = false;

  constructor(
    private readonly handlers: Handlers,
    context: Context,
  ) {
    this.bridges = new Map(Object.entries(handlers.bridges ?? {}));
    const why =
      contextRefusal(context) ??
      bridgesRefusal([...this.bridges.keys()]) ??
      ([...this.bridges.values()].every((b) => typeof b === "function")
        ? undefined
        : "each bridge offered is a function");
    if (why) throw new BridgeError("refused", why);
    this.context = structuredClone(context);
  }

  // offered names the bridges the host offers, as the handshake declares
  // them.
  offered(): string[] {
    return [...this.bridges.keys()];
  }

  // current is the context the UI sees now.
  current(): Context {
    return structuredClone(this.context);
  }

  // update sets a new context, such as another theme or language, and
  // tells the UI.
  update(next: Partial<Context>): void {
    const c = { ...this.context, ...structuredClone(next) };
    const why = contextRefusal(c);
    if (why) throw new BridgeError("refused", why);
    this.context = c;
    for (const l of this.listeners) l(this.current());
  }

  onContext(l: (c: Context) => void): () => void {
    this.listeners.add(l);
    return () => this.listeners.delete(l);
  }

  // request answers one request; push carries a subscription's data.
  async request(
    id: number,
    req: Request,
    deadline: number,
    push: (data: unknown) => void,
  ): Promise<Answer> {
    if (this.closed) return { ok: false, code: "closed", message: "the bridge is closed" };
    const why = requestRefusal(req);
    if (why) {
      this.handlers.refused?.(why);
      return { ok: false, code: "refused", message: why };
    }
    const ctl = new AbortController();
    this.open.get(id)?.abort();
    this.open.set(id, ctl);
    const ms = Math.min(Math.max(0, deadline), maxDeadline);
    const timer = req.op === "subscribe" ? undefined : setTimeout(() => ctl.abort("deadline"), ms);
    const until = new Promise<never>((_, reject) => {
      const stop = () =>
        reject(
          ctl.signal.reason === "deadline"
            ? new BridgeError("deadline", "the request's deadline passed")
            : ctl.signal.reason === "closed"
              ? new BridgeError("closed", "the bridge is closed")
              : new BridgeError("canceled", "the request was canceled"),
        );
      if (ctl.signal.aborted) stop();
      else ctl.signal.addEventListener("abort", stop, { once: true });
    });
    // a subscription's abort comes after its answer: nothing waits on it then
    until.catch(() => {});
    try {
      const value = await Promise.race([this.run(req, ctl.signal, push), until]);
      return { ok: true, value };
    } catch (e) {
      return fail(e);
    } finally {
      clearTimeout(timer);
      if (req.op !== "subscribe" && this.open.get(id) === ctl) this.open.delete(id);
    }
  }

  private async run(
    req: Request,
    signal: AbortSignal,
    push: (data: unknown) => void,
  ): Promise<unknown> {
    const h = this.handlers;
    switch (req.op) {
      case "context":
        return this.current();
      case "call":
        return h.call(req.route, req.body, signal);
      case "subscribe":
        if (!h.subscribe) throw new BridgeError("refused", `no topic ${JSON.stringify(req.topic)}`);
        await h.subscribe(req.topic, (d) => signal.aborted || push(d), signal);
        return undefined;
      case "navigate":
        await h.navigate(req.href);
        return undefined;
      case "toast":
        h.toast?.(req.message, req.tone);
        return undefined;
      case "confirm":
        if (!h.confirm) throw new BridgeError("refused", "the host asks no questions");
        return Boolean(await h.confirm(req.message, signal));
      case "event":
        if (!h.event) throw new BridgeError("refused", "the host takes no events");
        await h.event(req.name, req.value);
        return undefined;
      case "bridge": {
        const b = this.bridges.get(req.name);
        if (!b) {
          // prx's own client never sends one: the UI went round it
          h.refused?.(`a call of bridge ${JSON.stringify(req.name)}, which the host doesn't offer`);
          throw new BridgeError(
            "unoffered",
            `the host offers no bridge ${JSON.stringify(req.name)}`,
          );
        }
        return b(req.call, req.args, signal);
      }
    }
  }

  // cancel aborts a request or ends a subscription.
  cancel(id: number): void {
    this.open.get(id)?.abort("canceled");
    this.open.delete(id);
  }

  emit(name: unknown, value: unknown): void {
    const why = upRefusal({ t: "emit", name, value });
    if (why) {
      this.handlers.refused?.(why);
      return;
    }
    this.handlers.emit?.(name as keyof Emits, value as never);
  }

  // reset ends every request and subscription of the UI as it was: a
  // frame that loaded anew holds none of them.
  reset(): void {
    for (const c of this.open.values()) c.abort("closed");
    this.open.clear();
  }

  close(): void {
    this.closed = true;
    this.reset();
    this.listeners.clear();
  }
}

// ServeOptions say which frame the host answers.
export type ServeOptions = {
  // frame is the iframe the UI runs in; only its window is answered
  frame: HTMLIFrameElement;
  // origin is the frame's origin as its messages carry it: "null" for a
  // sandboxed frame without allow-same-origin, else the UI's own origin
  origin: string;
  // window is the host's window, which hears the frame's hello
  window?: Window;
};

// Served is a framed UI the host answers.
export type Served = {
  // update tells the UI a new context
  update(next: Partial<Context>): void;
  close(): void;
};

// serve answers the UI in opts.frame with handlers. The frame says hello
// to the host's origin; the host answers only a hello whose source is the
// frame's window and whose origin is opts.origin, with a new port each
// time (the frame loaded anew), and drops every other message.
export function serve(handlers: Handlers, context: Context, opts: ServeOptions): Served {
  const win = opts.window ?? window;
  const session = new Session(handlers, context);
  let port: MessagePort | undefined;
  let nonce = "";

  const send = (m: Down) => port?.postMessage(m);
  session.onContext((value) => send({ t: "context", value }));

  const listen = (p: MessagePort) => {
    p.onmessage = (e: MessageEvent) => {
      const m = e.data as Up;
      const why = upRefusal(m);
      if (why) {
        handlers.refused?.(why);
        return;
      }
      switch (m.t) {
        case "req":
          void session
            .request(
              m.id,
              m.req,
              m.deadline,
              (data) => p === port && p.postMessage({ t: "push", id: m.id, data }),
            )
            .then((a) => p === port && p.postMessage({ t: "res", id: m.id, ...a } as Down));
          return;
        case "cancel":
        case "unsub":
          session.cancel(m.id);
          return;
        case "emit":
          session.emit(m.name, m.value);
      }
    };
  };

  const onMessage = (e: MessageEvent) => {
    const source = opts.frame.contentWindow;
    if (!source || e.source !== source) return;
    if (!isObject(e.data) || e.data.prx !== hello) return;
    if (e.origin !== opts.origin) {
      handlers.refused?.(`a hello from ${e.origin}, not ${opts.origin}`);
      return;
    }
    if (typeof e.data.nonce !== "string" || e.data.nonce.length > 64) return;
    // the frame says hello until it hears back: one port for each load
    if (port && e.data.nonce === nonce) return;
    if (e.data.v !== version) {
      handlers.refused?.(`a hello of bridge version ${String(e.data.v)}, not ${version}`);
      return;
    }
    port?.close();
    session.reset();
    nonce = e.data.nonce;
    const ch = new MessageChannel();
    port = ch.port1;
    listen(port);
    // an opaque origin is reached by "*" alone: the source was checked
    // above, and only that window gets the port
    source.postMessage(
      { prx: welcome, v: version, nonce, bridges: session.offered() },
      opts.origin === "null" ? "*" : opts.origin,
      [ch.port2],
    );
  };

  win.addEventListener("message", onMessage);
  return {
    update: (next) => session.update(next),
    close: () => {
      win.removeEventListener("message", onMessage);
      session.close();
      port?.close();
      port = undefined;
    },
  };
}
