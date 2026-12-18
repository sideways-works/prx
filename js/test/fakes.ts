// Fakes of the browser's Worker and WebSocket, and a fetch that answers
// from a table, for the client's tests.
import { vi } from "vitest";

export class FakeWorker {
  static all: FakeWorker[] = [];
  static onPost: (w: FakeWorker, m: Record<string, unknown>) => void = () => {};
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onerror: ((e: { message: string; preventDefault: () => void }) => void) | null = null;
  onmessageerror: (() => void) | null = null;
  posted: Record<string, unknown>[] = [];
  terminated = false;
  constructor(readonly url: string) {
    FakeWorker.all.push(this);
  }
  postMessage(m: Record<string, unknown>) {
    this.posted.push(m);
    FakeWorker.onPost(this, m);
  }
  terminate() {
    this.terminated = true;
  }
  answer(data: unknown) {
    this.onmessage?.({ data });
  }
}

export class FakeSocket {
  static all: FakeSocket[] = [];
  static OPEN = 1;
  readyState = 0;
  sent: unknown[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((m: { data: string }) => void) | null = null;
  onclose: ((e: { code: number }) => void) | null = null;
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
  }
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
  send(s: string) {
    this.sent.push(JSON.parse(s));
  }
  push(m: unknown) {
    this.onmessage?.({ data: JSON.stringify(m) });
  }
  close(code = 1000) {
    this.readyState = 3;
    this.onclose?.({ code });
  }
}

export type Routes = Record<string, (init?: RequestInit) => unknown>;

// fakeFetch answers each request whose address starts with a route's key.
export function fakeFetch(table: Routes | (() => Routes)) {
  const calls: { url: string; init?: RequestInit }[] = [];
  const f = vi.fn(async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    const routes = typeof table === "function" ? table() : table;
    const k = Object.keys(routes).find((r) => url.startsWith(r));
    if (!k) return new Response("", { status: 404 });
    const body = routes[k]?.(init);
    if (body instanceof Uint8Array)
      return new Response(body as Uint8Array<ArrayBuffer>, {
        headers: { "Content-Length": String(body.length) },
      });
    return new Response(JSON.stringify(body), { headers: { "Content-Type": "application/json" } });
  });
  return { f, calls };
}

export const tick = () => new Promise((r) => setTimeout(r, 0));
