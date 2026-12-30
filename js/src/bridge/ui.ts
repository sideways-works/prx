// The plugin's side of the bridge: the Host a plugin's UI talks to. In a
// sandboxed frame it is bridged to the parent page over a MessagePort; in
// a page that trusts the plugin it reaches the host's handlers directly.
// The API is the same either way, and so are the checks.
import { type Handlers, Session } from "./host.js";
import {
  BridgeError,
  bridgesRefusal,
  type Context,
  contextRefusal,
  type Down,
  defaultDeadline,
  type Emits,
  emitRefusal,
  hello,
  hrefRefusal,
  isObject,
  maxDeadline,
  type Request,
  requestRefusal,
  type Tone,
  type Up,
  version,
  welcome,
} from "./wire.js";

export type CallOptions = {
  // signal cancels the request: it rejects with code "canceled"
  signal?: AbortSignal;
  // deadline is how long the request may take, in milliseconds
  deadline?: number;
};

// Bridge is one of the host's named bridges: its calls are the host's
// own, which the host checks on every call.
export interface Bridge {
  readonly name: string;
  // call makes the bridge's call op with args. It rejects with code
  // "unoffered" when the host doesn't offer the bridge, and "refused"
  // when the host refuses the call.
  call<T = unknown>(op: string, args?: unknown, opts?: CallOptions): Promise<T>;
}

// Host is what a plugin's UI asks of the page that mounted it.
export interface Host {
  // mode says how the UI reaches its host: "bridged" from a frame,
  // "direct" in a page that trusts the plugin
  readonly mode: "bridged" | "direct";
  // context is where the UI runs: the plugin, the mount, its props, the
  // viewer, the language and the look
  context(opts?: CallOptions): Promise<Context>;
  // onContext hears every new context, such as another theme or language
  onContext(listener: (c: Context) => void): () => void;
  // call asks one of the plugin's own routes, relative to them; the host
  // adds the viewer's identity, so the UI holds no credential
  call<T = unknown>(route: string, body?: unknown, opts?: CallOptions): Promise<T>;
  // subscribe hears a topic of the host's until the answer is called
  subscribe(
    topic: string,
    on: (data: unknown) => void,
    opts?: { onError?: (e: BridgeError) => void },
  ): () => void;
  // navigate takes the viewer to a path in the app or an http(s) address
  navigate(href: string, opts?: CallOptions): Promise<void>;
  toast(message: string, tone?: Tone): Promise<void>;
  confirm(message: string, opts?: CallOptions): Promise<boolean>;
  // event sends an event of the plugin's own element, such as change, to
  // the page, which sends it to the plugin
  event(name: string, value?: unknown, opts?: CallOptions): Promise<void>;
  // emit tells the host without waiting: height, shows, dirty or title
  emit<K extends keyof Emits>(name: K, value: Emits[K]): void;
  // bridge is the host's bridge of that name, offered or not: a call of
  // one the host doesn't offer rejects with code "unoffered" and never
  // reaches the host
  bridge(name: string): Bridge;
  // bridges names the bridges the host offers, as its handshake declared
  // them: none for a host that declares none
  bridges(): Promise<string[]>;
  close(): void;
}

// Link carries the client's messages: a port, or a session in the page.
type Link = { send(m: Up): void; close(): void };

type Pending = {
  resolve: (v: unknown) => void;
  reject: (e: BridgeError) => void;
  cleanup: () => void;
};

// Client is a Host over a link, which may not be ready yet: what it sends
// before then waits.
class Client implements Host {
  private link?: Link;
  private queue: Up[] = [];
  private next = 1;
  private readonly pending = new Map<number, Pending>();
  private readonly subs = new Map<
    number,
    { on: (d: unknown) => void; onError?: (e: BridgeError) => void }
  >();
  private readonly listeners = new Set<(c: Context) => void>();
  private failed?: BridgeError;
  // offered are the bridges the host's handshake declared, once it did
  private offered?: ReadonlySet<string>;
  private readonly ready: Promise<void>;
  private settle: () => void = () => {};

  constructor(readonly mode: "bridged" | "direct") {
    this.ready = new Promise((resolve) => {
      this.settle = resolve;
    });
  }

  // connected sends what waited over link, but a request its caller gave
  // up on before the handshake (its deadline passed, or it was canceled),
  // with its cancel, which never goes, and a call of a bridge the host
  // doesn't offer, which it rejects.
  connected(link: Link, offered: readonly string[]): void {
    this.link = link;
    this.offered = new Set(offered);
    for (const m of this.queue.splice(0)) {
      // subscriptions wait in subs, not pending
      if (m.t === "req" && m.req.op !== "subscribe" && !this.pending.has(m.id)) continue;
      if (m.t === "cancel" && !this.pending.has(m.id)) continue;
      if (m.t === "req" && m.req.op === "bridge" && !this.offered.has(m.req.name)) {
        this.pending.get(m.id)?.reject(unoffered(m.req.name));
        continue;
      }
      link.send(m);
    }
    this.settle();
  }

  // fail rejects what waits and refuses what follows.
  fail(e: BridgeError): void {
    this.failed ??= e;
    this.settle();
    this.queue = [];
    for (const p of [...this.pending.values()]) p.reject(e);
    for (const s of this.subs.values()) s.onError?.(e);
    this.subs.clear();
  }

  receive(m: Down): void {
    if (!isObject(m)) return;
    switch (m.t) {
      case "res": {
        const p = this.pending.get(m.id);
        if (!p) {
          if (!m.ok) {
            const s = this.subs.get(m.id);
            this.subs.delete(m.id);
            s?.onError?.(new BridgeError(m.code, m.message));
          }
          return;
        }
        if (m.ok) p.resolve(m.value);
        else p.reject(new BridgeError(m.code, m.message));
        return;
      }
      case "push":
        this.subs.get(m.id)?.on(m.data);
        return;
      case "context":
        if (contextRefusal(m.value)) return;
        for (const l of this.listeners) l(m.value);
    }
  }

  private send(m: Up): void {
    if (this.failed) return;
    if (this.link) this.link.send(m);
    else this.queue.push(m);
  }

  private request<T>(req: Request, opts: CallOptions = {}): Promise<T> {
    if (this.failed) return Promise.reject(this.failed);
    const why = requestRefusal(req);
    if (why) return Promise.reject(new BridgeError("refused", why));
    if (opts.signal?.aborted)
      return Promise.reject(new BridgeError("canceled", "the request was canceled"));
    if (req.op === "bridge" && this.offered && !this.offered.has(req.name))
      return Promise.reject(unoffered(req.name));
    const id = this.next++;
    const deadline = Math.min(Math.max(0, opts.deadline ?? defaultDeadline), maxDeadline);
    return new Promise<T>((resolve, reject) => {
      const timer = setTimeout(() => {
        this.send({ t: "cancel", id });
        p.reject(new BridgeError("deadline", "the request's deadline passed"));
      }, deadline);
      const abort = () => {
        this.send({ t: "cancel", id });
        p.reject(new BridgeError("canceled", "the request was canceled"));
      };
      opts.signal?.addEventListener("abort", abort, { once: true });
      const cleanup = () => {
        clearTimeout(timer);
        opts.signal?.removeEventListener("abort", abort);
        this.pending.delete(id);
      };
      const p: Pending = {
        resolve: (v) => {
          cleanup();
          resolve(v as T);
        },
        reject: (e) => {
          cleanup();
          reject(e);
        },
        cleanup,
      };
      this.pending.set(id, p);
      this.send({ t: "req", id, deadline, req });
    });
  }

  context(opts?: CallOptions): Promise<Context> {
    return this.request<Context>({ op: "context" }, opts);
  }

  onContext(listener: (c: Context) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  call<T = unknown>(route: string, body?: unknown, opts?: CallOptions): Promise<T> {
    return this.request<T>({ op: "call", route, body }, opts);
  }

  subscribe(
    topic: string,
    on: (data: unknown) => void,
    opts: { onError?: (e: BridgeError) => void } = {},
  ): () => void {
    const why = requestRefusal({ op: "subscribe", topic });
    const id = this.next++;
    if (why || this.failed) {
      queueMicrotask(() => opts.onError?.(this.failed ?? new BridgeError("refused", why ?? "")));
      return () => {};
    }
    this.subs.set(id, { on, onError: opts.onError });
    this.send({ t: "req", id, deadline: maxDeadline, req: { op: "subscribe", topic } });
    return () => {
      if (this.subs.delete(id)) this.send({ t: "unsub", id });
    };
  }

  navigate(href: string, opts?: CallOptions): Promise<void> {
    const why = hrefRefusal(href);
    if (why) return Promise.reject(new BridgeError("refused", why));
    return this.request<void>({ op: "navigate", href }, opts);
  }

  toast(message: string, tone: Tone = "info"): Promise<void> {
    return this.request<void>({ op: "toast", message, tone });
  }

  confirm(message: string, opts?: CallOptions): Promise<boolean> {
    return this.request<boolean>({ op: "confirm", message }, { deadline: maxDeadline, ...opts });
  }

  event(name: string, value?: unknown, opts?: CallOptions): Promise<void> {
    return this.request<void>({ op: "event", name, value }, opts);
  }

  emit<K extends keyof Emits>(name: K, value: Emits[K]): void {
    const why = emitRefusal(name, value);
    if (why) throw new BridgeError("refused", why);
    this.send({ t: "emit", name, value } as Up);
  }

  bridge(name: string): Bridge {
    return {
      name,
      call: <T>(op: string, args?: unknown, opts?: CallOptions) =>
        this.request<T>({ op: "bridge", name, call: op, args }, opts),
    };
  }

  async bridges(): Promise<string[]> {
    await this.ready;
    if (this.failed) throw this.failed;
    return [...(this.offered ?? [])];
  }

  close(): void {
    this.fail(new BridgeError("closed", "the bridge is closed"));
    this.listeners.clear();
    this.link?.close();
  }
}

const unoffered = (name: string) =>
  new BridgeError("unoffered", `the host offers no bridge ${JSON.stringify(name)}`);

// Direct is a trusted UI's host in the page, and how the page updates it.
export type Direct = {
  host: Host;
  update(next: Partial<Context>): void;
  close(): void;
};

// direct is a Host that reaches handlers in the page, for a UI the host
// trusts: the same API and checks as the bridge, with what it sends
// cloned as a port would.
export function direct(handlers: Handlers, context: Context): Direct {
  const session = new Session(handlers, context);
  const client = new Client("direct");
  const deliver = (m: Down) => queueMicrotask(() => client.receive(structuredClone(m)));
  session.onContext((value) => deliver({ t: "context", value }));
  client.connected(
    {
      send: (raw) => {
        const m = structuredClone(raw);
        switch (m.t) {
          case "req":
            void session
              .request(m.id, m.req, m.deadline, (data) => deliver({ t: "push", id: m.id, data }))
              .then((a) => deliver({ t: "res", id: m.id, ...a } as Down));
            return;
          case "cancel":
          case "unsub":
            session.cancel(m.id);
            return;
          case "emit":
            session.emit(m.name, m.value);
        }
      },
      close: () => session.close(),
    },
    session.offered(),
  );
  return {
    host: client,
    update: (next) => session.update(next),
    close: () => {
      client.close();
      session.close();
    },
  };
}

const attached = new WeakMap<Element, Host>();

// attach gives el, a trusted UI's element mounted in the page, its host:
// connect(el) from el or anything inside it finds it.
export function attach(el: Element, host: Host): void {
  attached.set(el, host);
}

export type ConnectOptions = {
  // origin is the host page's origin; by default the frame's address
  // names it in its fragment, as prx-host=<origin>
  origin?: string;
  // handshake is how long the frame waits for its host, in milliseconds
  handshake?: number;
  // window is the frame's window
  window?: Window;
};

let framed: Client | undefined;

// hostOrigin is the host's origin the frame's address names.
function hostOrigin(win: Window, given?: string): string {
  const o = given ?? new URLSearchParams(win.location.hash.slice(1)).get("prx-host") ?? "";
  try {
    if (o !== "" && new URL(o).origin === o) return o;
  } catch {}
  throw new BridgeError("unreachable", "the frame's address names no host origin (prx-host)");
}

// connect is the UI's host: the one attached to from or an element around
// it in a trusted page, else the frame's parent, bridged. A frame has one
// bridged host, made on the first call.
export function connect(from?: Element, opts: ConnectOptions = {}): Host {
  for (
    let el: Element | null = from ?? null;
    el;
    el = el.parentElement ?? (el.getRootNode() as ShadowRoot).host ?? null
  ) {
    const h = attached.get(el);
    if (h) return h;
  }
  const win = opts.window ?? window;
  if (win.parent === win)
    throw new BridgeError("unreachable", "no host: not in a frame, and none attached");
  if (framed) return framed;
  const origin = hostOrigin(win, opts.origin);
  const client = new Client("bridged");
  framed = client;
  const nonce = Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
  const say = () => win.parent.postMessage({ prx: hello, v: version, nonce }, origin);
  const onMessage = (e: MessageEvent) => {
    if (e.source !== win.parent || e.origin !== origin) return;
    if (!isObject(e.data) || e.data.prx !== welcome || e.data.nonce !== nonce) return;
    const port = e.ports[0];
    if (!port) return;
    win.removeEventListener("message", onMessage);
    clearInterval(again);
    clearTimeout(giveUp);
    port.onmessage = (m) => client.receive(m.data as Down);
    // an older host's welcome names no bridges: it offers none
    const bridges: unknown = e.data.bridges ?? [];
    client.connected(
      { send: (m) => port.postMessage(m), close: () => port.close() },
      bridgesRefusal(bridges) ? [] : (bridges as string[]),
    );
  };
  win.addEventListener("message", onMessage);
  // the host may start listening after the frame loads: say hello until
  // it answers
  const again = setInterval(say, 250);
  const giveUp = setTimeout(() => {
    clearInterval(again);
    win.removeEventListener("message", onMessage);
    client.fail(new BridgeError("unreachable", `no answer from the host at ${origin}`));
  }, opts.handshake ?? 10_000);
  say();
  return client;
}

// forget drops the frame's bridged host, for tests.
export function forget(): void {
  framed?.close();
  framed = undefined;
}
