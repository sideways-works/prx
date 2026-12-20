// A page's transport: how PageClient reaches the host that serves the
// page. It opens the page, says who the viewer is, carries what the page
// sends, and matches each answer to the event it answers, by whatever the
// host's wire calls it. PageClient keeps what it draws: the tree, the
// pending events, the worker. Two transports come built in:
// requestFirst, the first render from a request and then a socket that a
// token opens (the default), and socketFirst, a socket whose first message
// is the render, opened with the browser's cookies.
import type { Rendered, Reply } from "./wire.js";

// PageErrorCode is why a host refused an event or ended a page, the same
// whichever transport carried it:
//   signed_out  the viewer isn't signed in, or no longer is
//   forbidden   the viewer lacks the access the page or the action needs
//   gone        the page or its plugin is no longer there
//   invalid     the host couldn't read what the page sent
//   failed      anything else: the plugin or the host failed
export type PageErrorCode = "signed_out" | "forbidden" | "gone" | "invalid" | "failed";

// PageError is a refusal or an end: its code, and the host's own words
// when it sent some, for a log (a page shows the code in its reader's
// language).
export type PageError = { code: PageErrorCode; message?: string };

const codes = new Set<string>(["signed_out", "forbidden", "gone", "invalid", "failed"]);

// pageErrorCode reads a host's code: one it doesn't know is "failed".
export function pageErrorCode(c: unknown): PageErrorCode {
  return typeof c === "string" && codes.has(c) ? (c as PageErrorCode) : "failed";
}

// The close codes that end a page: not signed in, no access, no page.
const closes: Record<number, PageErrorCode> = {
  4401: "signed_out",
  4403: "forbidden",
  4404: "gone",
};

// closeError is the end a socket's close code says, or undefined when it
// says none and the page opens again.
export function closeError(code: number, reason?: string): PageError | undefined {
  const c = closes[code];
  if (!c) return undefined;
  return reason ? { code: c, message: reason } : { code: c };
}

// Render is a page rendered from scratch, as a transport hands it on:
// extra are the fields of the host's message that prx doesn't read, such
// as where the plugin's own UI is served.
export type Render = Omit<Rendered, "type" | "page" | "seq"> & {
  extra?: Record<string, unknown>;
};

// Answer is the host's answer to what the page sent, or a change it
// pushed, as a transport hands it on. event is the page's number of the
// event it answers; ops, when present, apply in order, the transport
// having dropped any it couldn't place; text is a refusal's words, and
// code its reason when the host gave one.
export type Answer = Omit<Reply, "seq" | "message"> & { code?: PageErrorCode };

// Sink is what a transport tells the page.
export type Sink = {
  render(r: Render): void;
  answer(a: Answer): void;
  // failed: the first render failed; the transport tries the socket still
  failed(): void;
  // lost: the connection dropped and the transport opens it again; what
  // was sent on it gets no answer. afresh: the page renders anew then.
  lost(afresh: boolean): void;
  // end: the host ended the page; the transport is done
  end(e: PageError): void;
};

// Outgoing is what the page sends: an event ({id, key, action, value,
// values}), a render again from its cells ({id, again: true}), or one of
// its own messages: changed cells, a read, new props.
export type Outgoing = Record<string, unknown> & { id?: number; type?: string };

// Opening is where a page opens: its props and its language.
export type Opening = { props: Record<string, string>; lang: string };

// Connection is one open page.
export type Connection = {
  // send hands the host a message; it answers whether the connection
  // took it, which it may not while it opens again
  send(m: Outgoing): boolean;
  close(): void;
  // headers are what the page's other requests carry to the host, such
  // as the worker's fetch of the plugin's build
  headers?(): Record<string, string>;
};

// Transport opens a page's connections. moves: new props move the open
// page; otherwise the page opens again, on a new connection, at them.
// worker: it carries a worker's cells and reads, so the plugin's worker
// may take the page over.
export type Transport = {
  readonly moves: boolean;
  readonly worker: boolean;
  open(sink: Sink, at: Opening): Connection;
};

// The fields of a render prx reads; the rest are its extra.
const rendered = new Set([
  "type",
  "page",
  "seq",
  "tree",
  "cells",
  "data",
  "data_errors",
  "messages",
  "live",
  "note",
  "wasm",
  "env",
  "fallback",
]);

// toRender hands on a host's render, its own fields as extra.
export function toRender(m: Record<string, unknown>): Render {
  const r = m as unknown as Rendered;
  const extra = Object.fromEntries(Object.entries(m).filter(([k]) => !rendered.has(k)));
  return {
    tree: r.tree,
    cells: r.cells ?? {},
    ...(r.data ? { data: r.data } : {}),
    ...(r.data_errors ? { data_errors: r.data_errors } : {}),
    ...(r.messages ? { messages: r.messages } : {}),
    ...(r.live !== undefined ? { live: r.live } : {}),
    ...(r.note !== undefined ? { note: r.note } : {}),
    ...(r.wasm ? { wasm: r.wasm } : {}),
    ...(r.env ? { env: r.env } : {}),
    ...(r.fallback !== undefined ? { fallback: r.fallback } : {}),
    ...(Object.keys(extra).length ? { extra } : {}),
  };
}

// wsURL is an address as a WebSocket's, resolved against the document's.
export function wsURL(address: string): string {
  const u = new URL(address, location.href);
  if (u.protocol === "https:") u.protocol = "wss:";
  else if (u.protocol === "http:") u.protocol = "ws:";
  return u.href;
}

// isEvent says whether a message is a person's event.
export function isEvent(m: Outgoing): boolean {
  return m.type === undefined && typeof m.key === "string" && typeof m.action === "string";
}

// isAgain says whether a message asks the host to render the page again
// from the cells it holds.
export function isAgain(m: Outgoing): boolean {
  return m.type === undefined && m.again === true && typeof m.id === "number";
}
