// A plugin's pages in the browser: its components, compiled to
// WebAssembly, run in a worker that has no network, no document and no
// token. The page fetches and compiles the module and posts it in; the
// worker answers trees and patches. One worker serves every open page of a
// build, and goes a while after the last one closes, or when it fails.
import type { Input, Value, WorkerOut } from "./wire.js";

// Where the browser runtime failed: downloading the module, compiling it,
// a security policy refusing it, starting the worker, handing it the
// module, loading wasm_exec.js, a first tree unlike the server's, no
// answer in time, or the worker dying once running.
export type Stage =
  | "fetch"
  | "compile"
  | "csp"
  | "worker"
  | "post"
  | "exec"
  | "mismatch"
  | "timeout"
  | "died";

export class BrowserFailure extends Error {
  constructor(
    readonly stage: Stage,
    readonly detail: string,
  ) {
    super(`${stage}: ${detail}`);
  }
}

// failure is what went wrong as a BrowserFailure, a compile refused by a
// security policy told apart.
export function failure(stage: Stage, e: unknown): BrowserFailure {
  if (e instanceof BrowserFailure) return e;
  const detail = e instanceof Error ? `${e.name}: ${e.message}` : String(e);
  if (
    (stage === "compile" || stage === "exec") &&
    /content.security.policy|unsafe-eval|\bCSP\b/i.test(detail)
  )
    return new BrowserFailure("csp", detail);
  return new BrowserFailure(stage, detail);
}

// WorkerIn is a call to one of the worker's pages, by the page's id.
export type WorkerIn = {
  op: "start" | "event" | "data" | "cells" | "settle" | "close" | "props";
  page_id: string;
  page?: string;
  env?: Record<string, unknown>;
  cells?: Record<string, unknown>;
  data?: Record<string, unknown>;
  data_errors?: Record<string, string>;
  event?: Input;
  action?: string;
  problem?: Value;
};

export type PluginWorker = {
  // call rejects with a BrowserFailure when the worker fails
  call: (msg: WorkerIn) => Promise<WorkerOut>;
  // listen hears the worker's pushes for a page, and its failure
  listen: (page: string, push: (o: WorkerOut) => void, dead: (e: BrowserFailure) => void) => void;
  release: (page: string) => void;
};

// WorkerOptions say where the host serves the worker's script and Go's
// wasm_exec.js, and how a module's request is made.
export type WorkerOptions = {
  // script is the address of prx's worker.js on the host's own origin
  script: string;
  // exec is the address of wasm_exec.js for a build; by default beside it
  exec?: (wasm: string) => string;
  // headers go with the module's request, such as its authorization
  headers?: () => Record<string, string>;
  // answerWithin is how long the worker may take to start or to answer a
  // call, in milliseconds; lingerFor, how long it stays once its last
  // page closed
  answerWithin?: number;
  lingerFor?: number;
  // log hears what happens, for a host's debug log
  log?: (what: string, detail?: Record<string, unknown>) => void;
};

export const answerWithin = 10_000;
export const lingerFor = 120_000;

type Loaded = PluginWorker & { uses: number; wake: () => void };

const loaded = new Map<string, Promise<Loaded>>();
const modules = new Map<string, Promise<WebAssembly.Module>>();

// pluginWorker is the worker running the build at wasm, started on first
// use and shared by every page of the build. The module is fetched and
// compiled once a session. It rejects with a BrowserFailure.
export function pluginWorker(wasm: string, opts: WorkerOptions): Promise<PluginWorker> {
  let p = loaded.get(wasm);
  if (!p) {
    const mine: Promise<Loaded> = start(wasm, opts, () => {
      if (loaded.get(wasm) === mine) loaded.delete(wasm);
    });
    p = mine;
    loaded.set(wasm, p);
    p.catch(() => loaded.get(wasm) === mine && loaded.delete(wasm));
  }
  return p.then((w) => {
    w.uses++;
    w.wake();
    return w;
  });
}

// compileAhead fetches and compiles a build before any of its pages
// opens, so opening one doesn't wait for it.
export function compileAhead(wasm: string, opts: WorkerOptions): void {
  if (!modules.has(wasm)) moduleOf(wasm, opts).catch(() => {});
}

function moduleOf(wasm: string, opts: WorkerOptions): Promise<WebAssembly.Module> {
  const had = modules.get(wasm);
  if (had) return had;
  const p = compile(wasm, opts);
  modules.set(wasm, p);
  p.catch(() => modules.get(wasm) === p && modules.delete(wasm));
  return p;
}

async function compile(wasm: string, opts: WorkerOptions): Promise<WebAssembly.Module> {
  let res: Response;
  try {
    res = await fetch(wasm, { headers: opts.headers?.() ?? {} });
  } catch (e) {
    throw failure("fetch", e);
  }
  if (!res.ok) throw new BrowserFailure("fetch", `HTTP ${res.status}`);
  try {
    // a browser without compileStreaming, or a response it won't stream,
    // compiles the bytes
    const streams =
      typeof WebAssembly.compileStreaming === "function" &&
      res.headers.get("Content-Type")?.startsWith("application/wasm");
    return streams
      ? await WebAssembly.compileStreaming(res)
      : await WebAssembly.compile(await res.arrayBuffer());
  } catch (e) {
    throw failure("compile", e);
  }
}

async function start(wasm: string, opts: WorkerOptions, forget: () => void): Promise<Loaded> {
  const within = opts.answerWithin ?? answerWithin;
  const log = opts.log ?? (() => {});
  const module = await moduleOf(wasm, opts);
  let worker: Worker;
  try {
    worker = new Worker(opts.script);
  } catch (e) {
    throw failure("worker", e);
  }
  const waiting = new Map<
    number,
    { ok: (o: WorkerOut) => void; fail: (e: BrowserFailure) => void }
  >();
  const pages = new Map<
    string,
    { push: (o: WorkerOut) => void; dead: (e: BrowserFailure) => void }
  >();
  // pushes for a page that started and isn't listening yet
  const early = new Map<string, WorkerOut[]>();
  let idle: ReturnType<typeof setTimeout> | undefined;
  let next = 1;
  let gone: BrowserFailure | null = null;

  await new Promise<void>((ok, fail) => {
    const timer = setTimeout(() => {
      worker.terminate();
      fail(new BrowserFailure("timeout", `the worker didn't start within ${within / 1000} s`));
    }, within);
    const stop = (e: BrowserFailure) => {
      clearTimeout(timer);
      worker.terminate();
      fail(e);
    };
    worker.onmessage = (e: MessageEvent) => {
      const m = e.data ?? {};
      if (m.mark) log(m.mark, { ms: m.ms });
      else if (m.ready) {
        clearTimeout(timer);
        ok();
      } else if (m.failed) stop(failure(m.stage ?? "compile", String(m.failed)));
    };
    worker.onerror = (e) => {
      e.preventDefault?.();
      stop(new BrowserFailure("worker", e.message || "the worker's script didn't run"));
    };
    worker.onmessageerror = () =>
      stop(new BrowserFailure("post", "the worker couldn't read the module"));
    try {
      const exec = opts.exec?.(wasm) ?? new URL("wasm_exec.js", new URL(wasm, location.href)).href;
      worker.postMessage({ module, exec });
    } catch (e) {
      stop(failure("post", e));
    }
  });

  // die ends the worker for every page it serves, and every call waiting.
  const die = (e: BrowserFailure) => {
    if (gone) return;
    gone = e;
    log("worker died", { stage: e.stage, reason: e.detail });
    worker.terminate();
    forget();
    for (const w of waiting.values()) w.fail(e);
    waiting.clear();
    for (const p of pages.values()) p.dead(e);
    pages.clear();
  };

  worker.onerror = (e) => {
    e.preventDefault?.();
    die(new BrowserFailure("died", e.message || "the worker failed"));
  };
  worker.onmessageerror = () =>
    die(new BrowserFailure("died", "a message from the worker didn't arrive"));
  worker.onmessage = (e: MessageEvent) => {
    const m = e.data ?? {};
    if (m.exited || m.failed) {
      die(new BrowserFailure("died", m.failed ? String(m.failed) : "the plugin's program exited"));
      return;
    }
    let out: WorkerOut;
    try {
      out = typeof m.out === "string" ? (JSON.parse(m.out) as WorkerOut) : {};
    } catch {
      die(new BrowserFailure("died", "the worker answered something that isn't JSON"));
      return;
    }
    if (m.push) {
      const to = pages.get(m.push);
      if (to) to.push(out);
      else early.set(m.push, [...(early.get(m.push) ?? []), out].slice(-50));
    } else if (typeof m.id === "number") {
      waiting.get(m.id)?.ok(out);
      waiting.delete(m.id);
    }
  };

  const w: Loaded = {
    uses: 0,
    wake: () => {
      clearTimeout(idle);
      idle = undefined;
    },
    call: (msg) =>
      new Promise((ok, fail) => {
        if (gone) {
          fail(gone);
          return;
        }
        const id = next++;
        const timer = setTimeout(
          () =>
            die(
              new BrowserFailure("timeout", `the worker didn't answer within ${within / 1000} s`),
            ),
          within,
        );
        waiting.set(id, {
          ok: (o) => {
            clearTimeout(timer);
            ok(o);
          },
          fail: (e) => {
            clearTimeout(timer);
            fail(e);
          },
        });
        try {
          worker.postMessage({ id, call: JSON.stringify(msg) });
        } catch (e) {
          die(failure("died", e));
        }
      }),
    listen: (page, push, dead) => {
      if (gone) {
        dead(gone);
        return;
      }
      pages.set(page, { push, dead });
      const held = early.get(page) ?? [];
      early.delete(page);
      for (const o of held) push(o);
    },
    release: (page) => {
      pages.delete(page);
      early.delete(page);
      w.uses--;
      if (gone) return;
      void w.call({ op: "close", page_id: page }).catch(() => {});
      if (w.uses > 0) return;
      // the last page went: the worker stays a while for the build's next
      // page, then goes quietly
      clearTimeout(idle);
      idle = setTimeout(() => {
        if (gone || w.uses > 0) return;
        gone = new BrowserFailure("died", "its last page closed");
        worker.terminate();
        forget();
        for (const c of waiting.values()) c.fail(gone);
        waiting.clear();
      }, opts.lingerFor ?? lingerFor);
    },
  };
  return w;
}

// forgetWorkers drops every worker and module this page holds, for tests
// and for a host that signs out.
export function forgetWorkers(): void {
  loaded.clear();
  modules.clear();
}
