// requestFirst, the default transport: the first render comes from a
// request, then patches over a WebSocket whose first message is the
// viewer's bearer token; with live updates off, messages go as plain
// requests. Patches are numbered (seq): a gap renders the page anew. The
// host's routes, under a page's address (base):
//   GET  base?<props>&lang=<lang>  renders the page from scratch: Rendered
//   POST base/events               a message as a request: Reply
//   WS   base/live                 the page socket: its first message is
//                                  {token, page, lang, props}; then
//                                  messages one way and Rendered or Reply
//                                  the other
// A close with 4401, 4403 or 4404, or a first request answered 401, 403
// or 404, ends the page.
import {
  type Answer,
  type Connection,
  closeError,
  type Opening,
  type Outgoing,
  type PageErrorCode,
  pageErrorCode,
  type Sink,
  type Transport,
  toRender,
  wsURL,
} from "./transport.js";
import type { Rendered, Reply } from "./wire.js";

export type RequestFirstOptions = {
  // base is the page's address on the host
  base: string;
  // token is the viewer's bearer token for the host, or null
  token?: () => string | null;
};

// requestFirst reaches a page at base, with the viewer's token.
export function requestFirst(opts: RequestFirstOptions): Transport {
  return { moves: true, open: (sink, at) => new RequestFirst(opts, sink, at) };
}

// The first request's statuses that end the page.
const statuses: Record<number, PageErrorCode> = {
  401: "signed_out",
  403: "forbidden",
  404: "gone",
};

class RequestFirst implements Connection {
  private id = "";
  private seq = 0;
  private live = true;
  private wait = 500;
  private ws: WebSocket | null = null;
  private done = false;
  private readonly unsent: Outgoing[] = [];
  private props: Record<string, string>;

  constructor(
    private readonly opts: RequestFirstOptions,
    private readonly sink: Sink,
    private readonly at: Opening,
  ) {
    this.props = at.props;
    void this.first();
  }

  headers(): Record<string, string> {
    const t = this.opts.token?.();
    return t ? { Authorization: `Bearer ${t}` } : {};
  }

  // send sends a message over the socket, or, with live updates off, as a
  // request whose answer is the reply. A read always goes as a request:
  // its answer is data, never a patch, so it keeps no order with the
  // socket's. Until the socket is open, it keeps the last hundred.
  send(m: Outgoing): boolean {
    if (this.done) return false;
    if (m.type === "props" && m.props) this.props = m.props as Record<string, string>;
    if (!this.live || m.type === "read") {
      this.post(m);
      return true;
    }
    if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify(m));
    else if (this.unsent.push(m) > 100) this.unsent.shift();
    return true;
  }

  close() {
    this.done = true;
    const ws = this.ws;
    this.ws = null;
    ws?.close();
  }

  private end(code: PageErrorCode, message?: string) {
    if (this.done) return;
    this.close();
    this.sink.end(message ? { code, message } : { code });
  }

  private post(m: Outgoing) {
    const { need, ...msg } = m;
    void fetch(`${this.opts.base}/events`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...this.headers() },
      body: JSON.stringify({ ...msg, page: this.id }),
    })
      .then((res) => (res.ok ? (res.json() as Promise<Reply>) : null))
      .catch(() => null)
      .then((r) => {
        if (this.done) return;
        // a read with no answer fails, so the worker asks no more for it
        if (!r && typeof need === "string")
          this.sink.answer({ type: "data", id: need, error: "unanswered" });
        if (r && (r.type !== "patch" || r.seq || r.event)) this.reply(r);
      });
  }

  private render(r: Rendered) {
    this.id = r.page;
    this.seq = r.seq;
    this.live = r.live !== false;
    this.sink.render(toRender(r as unknown as Record<string, unknown>));
  }

  // reply hands on the host's answer: a patch out of order means one was
  // lost, so the page renders from scratch, and its ops apply in order.
  private reply(r: Reply) {
    if (r.type === "data") {
      this.sink.answer(r);
      return;
    }
    let ops: Answer["ops"];
    if (r.seq) {
      if (r.seq !== this.seq + 1 || !this.id) {
        this.id = "";
        this.ws?.close();
        return;
      }
      this.seq = r.seq;
      ops = r.ops ?? [];
    }
    const { seq: _, message, ops: __, data, ...rest } = r;
    this.sink.answer({
      ...rest,
      ...(ops ? { ops, ...(data ? { data } : {}) } : {}),
      ...(r.type === "patch" ? {} : { text: r.text ?? { v: message ?? "" } }),
    });
  }

  private connect() {
    if (this.done || !this.live) return;
    const sock = new WebSocket(wsURL(`${this.opts.base}/live`));
    this.ws = sock;
    sock.onopen = () => {
      this.wait = 500;
      sock.send(
        JSON.stringify({
          token: this.opts.token?.() ?? null,
          page: this.id,
          lang: this.at.lang,
          props: this.props,
        }),
      );
      for (const m of this.unsent.splice(0)) sock.send(JSON.stringify(m));
    };
    sock.onmessage = (m) => {
      if (this.done) return;
      const msg = JSON.parse(String(m.data)) as Rendered | Reply | { type: "error" };
      if (msg.type === "render") this.render(msg as Rendered);
      else if (msg.type === "error") {
        const e = msg as { code?: unknown; message?: unknown };
        this.end(pageErrorCode(e.code), typeof e.message === "string" ? e.message : undefined);
      } else this.reply(msg as Reply);
    };
    sock.onclose = (e) => {
      if (this.ws === sock) this.ws = null;
      if (this.done) return;
      const ended = closeError(e.code, e.reason);
      if (ended) {
        this.end(ended.code, ended.message);
        return;
      }
      // no reply comes for what was sent on it
      this.sink.lost(false);
      setTimeout(() => this.connect(), this.wait);
      this.wait = Math.min(this.wait * 2, 15_000);
    };
  }

  private async first() {
    const q = new URLSearchParams({ ...this.props, lang: this.at.lang });
    try {
      const r = await fetch(`${this.opts.base}?${q}`, { headers: this.headers() });
      if (this.done) return;
      const ended = statuses[r.status];
      if (ended) {
        this.end(ended);
        return;
      }
      if (!r.ok) throw new Error(String(r.status));
      this.render((await r.json()) as Rendered);
    } catch {
      if (this.done) return;
      this.sink.failed();
    }
    this.connect();
  }
}
