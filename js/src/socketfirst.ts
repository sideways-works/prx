// socketFirst: one WebSocket per open page, which the browser opens with
// its cookies, so nothing is sent first and no token reaches the page. The
// host draws the page first: its first message is the render. Then each
// event is answered by its id, and changes the host's server runs arrive
// as patches with none. A render again from the page's cells
// ({id, again: true}) is answered as an event is. Its messages:
//   {type: "render", seq?, tree, cells, messages, ...}  the page, from scratch
//   {type: "patch", seq, id?, ops}                    an event's change, or a push
//   {type: "problem", seq?, id?, problem, ops?}       the plugin's own refusal
//   {type: "refused", seq?, id, code}                 refused before the plugin ran
//   {type: "error", code, message?}                   the page ends; the host closes
// Patches are numbered: each seq is one past the last, from the render's
// (0 when it has none). A patch, or a problem with ops, whose seq is
// missing, repeats or skips one means a change was lost, as does any
// message whose seq does: the page opens again and the host renders it
// anew.
// A close with 4401, 4403 or 4404 ends the page too. Any other close
// opens the page again, and the host renders it anew, as long as it
// takes. A host that refuses the upgrade (401, 403, 404) is a close the
// browser hides the status of, as is a network that is down: after a few
// closes before the host said anything, probe says which. Only a code
// ends the page; a probe that can't tell lets it keep trying.
// It carries a person's events and the page's render again alone: no
// props (a new place opens the page again), no worker's reads or cells.
import {
  type Connection,
  closeError,
  isAgain,
  isEvent,
  type Opening,
  type Outgoing,
  type PageErrorCode,
  pageErrorCode,
  type Sink,
  type Transport,
  toRender,
  wsURL,
} from "./transport.js";
import type { Op, Value } from "./wire.js";

export type SocketFirstOptions = {
  // url is the page socket's address, or makes it from where the page
  // opens: it carries the props, which nothing else sends, encoded as
  // the host reads them; a relative address resolves against the
  // document's
  url: string | ((at: Opening) => string);
  // credentials say how the host knows the viewer: "cookie", the cookies
  // the browser sends with the upgrade (the host checks its Origin)
  credentials: "cookie";
  // probe says why the host refused the socket before it said anything,
  // such as "signed_out" when the viewer's session ended, or "gone", which
  // end the page. It answers undefined, or fails, when it can't tell, as
  // while the network is down or the host restarts: the page keeps
  // opening again, and asks again after as many closes. Without it the
  // page keeps opening again.
  probe?: () => Promise<PageErrorCode | undefined>;
  // tries is how many closes in a row, before the host said anything,
  // the page takes before it probes; 3 unless set
  tries?: number;
  // socket makes the WebSocket; the browser's by default
  socket?: (url: string) => WebSocket;
};

// socketFirst reaches a page over a socket the browser's cookies open.
export function socketFirst(opts: SocketFirstOptions): Transport {
  return { moves: false, worker: false, open: (sink, at) => new SocketFirst(opts, sink, at) };
}

type Message = {
  type?: unknown;
  id?: unknown;
  seq?: unknown;
  ops?: Op[];
  problem?: Value;
  code?: unknown;
  message?: unknown;
};

const firstWait = 500;
const longestWait = 15_000;

class SocketFirst implements Connection {
  private ws: WebSocket | null = null;
  private done = false;
  // drawn: this socket brought the page's render, so events may go
  private drawn = false;
  // seq: the last patch's number this socket brought
  private seq = 0;
  private early = 0;
  private wait = firstWait;
  private retry: ReturnType<typeof setTimeout> | undefined;

  constructor(
    private readonly opts: SocketFirstOptions,
    private readonly sink: Sink,
    private readonly at: Opening,
  ) {
    this.connect();
  }

  // send sends a person's event, or a render again, once the page
  // rendered on this socket; it takes nothing else, and nothing while the
  // page opens again.
  send(m: Outgoing): boolean {
    const ws = this.ws;
    if (this.done || !ws || ws.readyState !== WebSocket.OPEN || !this.drawn) return false;
    if (isAgain(m)) {
      ws.send(JSON.stringify({ id: m.id, again: true }));
      return true;
    }
    if (!isEvent(m)) return false;
    const { id, key, action, value, values } = m;
    ws.send(JSON.stringify({ id, key, action, value, values }));
    return true;
  }

  close() {
    this.done = true;
    clearTimeout(this.retry);
    const ws = this.ws;
    this.ws = null;
    ws?.close();
  }

  private end(code: PageErrorCode, message?: string) {
    if (this.done) return;
    this.close();
    this.sink.end(message ? { code, message } : { code });
  }

  private receive(m: Message) {
    const event = typeof m.id === "number" ? m.id : undefined;
    const id = event !== undefined ? { event } : {};
    switch (m.type) {
      case "render":
        this.drawn = true;
        this.seq = typeof m.seq === "number" ? m.seq : 0;
        this.sink.render(toRender(m as Record<string, unknown>));
        return;
      case "patch":
        if (this.drawn && this.next(m))
          this.sink.answer({ type: "patch", ...id, ops: m.ops ?? [] });
        return;
      case "problem":
        if (this.drawn && !this.next(m)) return;
        this.sink.answer({
          type: "problem",
          ...id,
          ...(this.drawn && m.ops ? { ops: m.ops } : {}),
          text: m.problem ?? { v: "" },
        });
        return;
      case "refused":
        if (this.drawn && !this.next(m)) return;
        this.sink.answer({ type: "refused", ...id, code: pageErrorCode(m.code) });
        return;
      case "error":
        this.end(pageErrorCode(m.code), typeof m.message === "string" ? m.message : undefined);
        return;
    }
  }

  // next says whether m comes in order: a patch, a message with ops, or
  // one with a seq carries the number one past the last. One that
  // doesn't means a change was lost, so the page opens again, afresh.
  private next(m: Message): boolean {
    if (m.seq === undefined && m.type !== "patch" && !m.ops?.length) return true;
    if (m.seq === this.seq + 1) {
      this.seq = m.seq;
      return true;
    }
    this.reopen();
    return false;
  }

  // reopen drops this socket at once, so nothing more it brings reaches
  // the page and no event goes on it, and opens the page again.
  private reopen() {
    const ws = this.ws;
    this.ws = null;
    this.drawn = false;
    this.sink.lost(true);
    ws?.close();
    this.later();
  }

  private connect() {
    if (this.done) return;
    const url = typeof this.opts.url === "function" ? this.opts.url(this.at) : this.opts.url;
    const make = this.opts.socket ?? ((u: string) => new WebSocket(u));
    const sock = make(wsURL(url));
    this.ws = sock;
    this.drawn = false;
    let heard = false;
    sock.onmessage = (e) => {
      if (this.ws !== sock || this.done) return;
      heard = true;
      this.early = 0;
      this.wait = firstWait;
      let m: Message;
      try {
        m = JSON.parse(String(e.data)) as Message;
      } catch {
        return;
      }
      if (m && typeof m === "object") this.receive(m);
    };
    sock.onclose = (e) => {
      if (this.ws !== sock || this.done) return;
      this.ws = null;
      const ended = closeError(e.code, e.reason);
      if (ended) {
        this.end(ended.code, ended.message);
        return;
      }
      // the node went away, or the connection dropped: the page opens
      // again, afresh, wherever the host serves it
      this.sink.lost(true);
      // the browser hides why a host refused the upgrade: after a few
      // closes before it said anything, ask
      const probe = this.opts.probe;
      if (!heard && probe && ++this.early >= (this.opts.tries ?? 3)) {
        this.early = 0;
        void probe().then(
          (why) => (why === undefined ? this.later() : this.end(pageErrorCode(why))),
          () => this.later(),
        );
        return;
      }
      this.later();
    };
  }

  // later opens the page again after the wait, each wait longer.
  private later() {
    if (this.done) return;
    this.retry = setTimeout(() => this.connect(), this.wait);
    this.wait = Math.min(this.wait * 2, longestWait);
  }
}
