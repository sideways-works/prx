// The bridge's connect and mountElement, built from js/src/bridge by
// js/scripts/reference.mjs (npm run reference): edit the source, not this.

// src/wire.ts
var kinds = [
  "stack",
  "row",
  "grid",
  "section",
  "heading",
  "text",
  "link",
  "button",
  "form",
  "field",
  "select",
  "checkbox",
  "table",
  "table-row",
  "status",
  "chart",
  "empty",
  "loading",
  "dialog",
  "tabs",
  "tab",
  "list",
  "item",
  "image",
  "download",
  "logo",
  "shell",
  "sidenav",
  "navgroup",
  "navitem",
  "para",
  "tiles",
  "tile",
  "filters",
  "segments",
  "data",
  "data-row",
  "card",
  "check",
  "tag",
  "command",
  "copy",
  "crumbs",
  "header",
  "facts",
  "fact",
  "markdown",
  "radios",
  "callout",
  "panel",
  "split",
  "pills",
  "glyph",
  "title",
  "name",
  "chips",
  "skeleton",
  "spark",
  "bars",
  "bar",
  "embed",
  "meter",
  "element"
];

// src/check.ts
var known = new Set(kinds);
function safeHref(h) {
  if (/[\\\0\r\n\t ]/.test(h)) return false;
  return h.startsWith("/") && !h.startsWith("//") || h.startsWith("https://");
}
var reservedPrefixes = ["piperun-"];
function tagRefusal(tag) {
  if (typeof tag !== "string" || !/^[a-z][a-z0-9]*(-[a-z0-9]+)+$/.test(tag) || tag.length > 100)
    return `element ${JSON.stringify(tag)}: a custom element's name`;
  if (reservedPrefixes.some((p) => tag.startsWith(p)))
    return `element ${tag}: one of the host's look`;
  return void 0;
}

// src/bridge/wire.ts
var BridgeError = class extends Error {
  code;
  constructor(code, message) {
    super(message);
    this.name = "BridgeError";
    this.code = code;
  }
};
var hello = "prx-bridge-hello";
var welcome = "prx-bridge-welcome";
var version = 1;
var maxBridges = 32;
var maxDeadline = 10 * 6e4;
var defaultDeadline = 3e4;
var isObject = (v) => typeof v === "object" && v !== null && !Array.isArray(v);
var isStrings = (v) => isObject(v) && Object.values(v).every((s) => typeof s === "string");
function routeRefusal(route) {
  if (typeof route !== "string" || route === "" || route.length > 2048)
    return "a route is a path relative to the plugin's own routes";
  const [path = "", ...rest] = route.split("?");
  const query = rest.join("?");
  if (/[\\ #]/.test(route)) return `route ${JSON.stringify(route)}: no spaces, controls, \\ or #`;
  if (!/^[A-Za-z0-9._~!$&'()*+,;=@%/-]+$/.test(path))
    return `route ${JSON.stringify(route)}: a path relative to the plugin's own routes`;
  if (path.split("/").some((s) => s === "" || s === "." || s === ".."))
    return `route ${JSON.stringify(route)}: no empty, . or .. segment`;
  if (/%2e|%2f|%5c/i.test(path)) return `route ${JSON.stringify(route)}: no encoded . / or \\`;
  if (query.length > 0 && !/^[A-Za-z0-9._~!$&'()*+,;=:@%/?-]*$/.test(query))
    return `route ${JSON.stringify(route)}: its query`;
  return void 0;
}
function bridgeNameRefusal(name) {
  return typeof name === "string" && name.length <= 64 && /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/.test(name) ? void 0 : `bridge ${JSON.stringify(name)}: lower-case words joined by dashes, at most 64 characters`;
}
function bridgeCallRefusal(op) {
  return typeof op === "string" && op.length <= 64 && /^[a-z][a-z0-9]*([._-][a-z0-9]+)*$/.test(op) ? void 0 : `call ${JSON.stringify(op)}: lower-case words joined by dots, dashes or underscores, at most 64 characters`;
}
function bridgesRefusal(names) {
  if (!Array.isArray(names) || names.length > maxBridges)
    return `the bridges offered: a list of at most ${maxBridges} names`;
  for (const n of names) {
    const why = bridgeNameRefusal(n);
    if (why) return why;
    if (n.startsWith("prx-")) return `bridge ${JSON.stringify(n)}: prx keeps the prefix prx-`;
  }
  return new Set(names).size === names.length ? void 0 : "the bridges offered: each named once";
}
function hrefRefusal(href) {
  if (typeof href !== "string" || href.length > 2048) return "an address";
  if (safeHref(href) || /^http:\/\/[^/\\\s]/.test(href) && !/[\\\0\r\n\t ]/.test(href))
    return void 0;
  return `address ${JSON.stringify(href)}: a path in the app or an http(s) address`;
}
var tones = /* @__PURE__ */ new Set(["info", "success", "warning", "danger"]);
var words = (v, max) => typeof v === "string" && v.length > 0 && v.length <= max;
function requestRefusal(r) {
  if (!isObject(r)) return "a request";
  switch (r.op) {
    case "context":
      return void 0;
    case "call":
      return routeRefusal(r.route);
    case "subscribe":
      return words(r.topic, 256) ? void 0 : "a topic";
    case "navigate":
      return hrefRefusal(r.href);
    case "toast":
      return words(r.message, 500) && tones.has(String(r.tone)) ? void 0 : "a toast's words and tone";
    case "confirm":
      return words(r.message, 500) ? void 0 : "a question's words";
    case "event":
      return typeof r.name === "string" && /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/.test(r.name) && r.name.length <= 64 ? void 0 : "an event's name: lower-case words joined by dashes";
    case "bridge":
      return bridgeNameRefusal(r.name) ?? bridgeCallRefusal(r.call);
    default:
      return `no request ${JSON.stringify(r.op)}`;
  }
}
function emitRefusal(name, value) {
  switch (name) {
    case "height":
      return typeof value === "number" && Number.isFinite(value) && value >= 0 && value <= 1e5 ? void 0 : "a height in CSS pixels, from 0 to 100000";
    case "shows":
    case "dirty":
      return typeof value === "boolean" ? void 0 : `${name}: true or false`;
    case "title":
      return typeof value === "string" && value.length <= 200 ? void 0 : "a title of 200 characters at most";
    default:
      return `no event ${JSON.stringify(name)}`;
  }
}
function contextRefusal(c) {
  if (!isObject(c)) return "a context";
  if (typeof c.plugin !== "string" || typeof c.lang !== "string")
    return "a context's plugin and language";
  if (c.dir !== "ltr" && c.dir !== "rtl") return "a context's direction";
  if (c.theme !== "light" && c.theme !== "dark") return "a context's theme";
  if (!isStrings(c.props) || !isStrings(c.tokens)) return "a context's props and tokens";
  if (!isObject(c.caller) || typeof c.caller.name !== "string" || typeof c.caller.role !== "string")
    return "a context's caller";
  if (c.element !== void 0) {
    if (!isObject(c.element) || typeof c.element.tag !== "string" || !isObject(c.element.fields))
      return "a context's element: its tag and fields";
    const why = tagRefusal(c.element.tag);
    if (why) return why;
  }
  return void 0;
}

// src/bridge/element.ts
async function mountElement(host, root = document.body) {
  const ctx = await host.context();
  if (!ctx.element) return void 0;
  const { tag } = ctx.element;
  await customElements.whenDefined(tag);
  const el = document.createElement(tag);
  let last = {};
  const set = (fields) => {
    const next = {};
    for (const [k, v] of Object.entries(fields)) {
      next[k] = JSON.stringify(v) ?? "";
      if (next[k] !== last[k]) el[k] = v;
    }
    last = next;
  };
  set(ctx.element.fields);
  host.onContext((c) => {
    if (c.element?.tag === tag) set(c.element.fields);
  });
  el.addEventListener("prx-event", (e) => {
    const d = e.detail;
    if (d && typeof d.name === "string") void host.event(d.name, d.value).catch(() => {
    });
  });
  root.append(el);
  const html = document.documentElement;
  let told = -1;
  const tell = () => {
    const h = Math.ceil(html.getBoundingClientRect().height);
    if (h === told) return;
    told = h;
    host.emit("height", h);
  };
  const sizes = new ResizeObserver(tell);
  sizes.observe(html);
  sizes.observe(document.body);
  tell();
  return el;
}

// src/bridge/ui.ts
var Client = class {
  constructor(mode) {
    this.mode = mode;
    this.ready = new Promise((resolve) => {
      this.settle = resolve;
    });
  }
  mode;
  link;
  queue = [];
  next = 1;
  pending = /* @__PURE__ */ new Map();
  subs = /* @__PURE__ */ new Map();
  listeners = /* @__PURE__ */ new Set();
  failed;
  // offered are the bridges the host's handshake declared, once it did
  offered;
  ready;
  settle = () => {
  };
  // connected sends what waited over link, but a request its caller gave
  // up on before the handshake (its deadline passed, or it was canceled),
  // with its cancel, which never goes, and a call of a bridge the host
  // doesn't offer, which it rejects.
  connected(link, offered) {
    this.link = link;
    this.offered = new Set(offered);
    for (const m of this.queue.splice(0)) {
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
  fail(e) {
    this.failed ??= e;
    this.settle();
    this.queue = [];
    for (const p of [...this.pending.values()]) p.reject(e);
    for (const s of this.subs.values()) s.onError?.(e);
    this.subs.clear();
  }
  receive(m) {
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
  send(m) {
    if (this.failed) return;
    if (this.link) this.link.send(m);
    else this.queue.push(m);
  }
  request(req, opts = {}) {
    if (this.failed) return Promise.reject(this.failed);
    const why = requestRefusal(req);
    if (why) return Promise.reject(new BridgeError("refused", why));
    if (opts.signal?.aborted)
      return Promise.reject(new BridgeError("canceled", "the request was canceled"));
    if (req.op === "bridge" && this.offered && !this.offered.has(req.name))
      return Promise.reject(unoffered(req.name));
    const id = this.next++;
    const deadline = Math.min(Math.max(0, opts.deadline ?? defaultDeadline), maxDeadline);
    return new Promise((resolve, reject) => {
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
      const p = {
        resolve: (v) => {
          cleanup();
          resolve(v);
        },
        reject: (e) => {
          cleanup();
          reject(e);
        },
        cleanup
      };
      this.pending.set(id, p);
      this.send({ t: "req", id, deadline, req });
    });
  }
  context(opts) {
    return this.request({ op: "context" }, opts);
  }
  onContext(listener) {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }
  call(route, body, opts) {
    return this.request({ op: "call", route, body }, opts);
  }
  subscribe(topic, on, opts = {}) {
    const why = requestRefusal({ op: "subscribe", topic });
    const id = this.next++;
    if (why || this.failed) {
      queueMicrotask(() => opts.onError?.(this.failed ?? new BridgeError("refused", why ?? "")));
      return () => {
      };
    }
    this.subs.set(id, { on, onError: opts.onError });
    this.send({ t: "req", id, deadline: maxDeadline, req: { op: "subscribe", topic } });
    return () => {
      if (this.subs.delete(id)) this.send({ t: "unsub", id });
    };
  }
  navigate(href, opts) {
    const why = hrefRefusal(href);
    if (why) return Promise.reject(new BridgeError("refused", why));
    return this.request({ op: "navigate", href }, opts);
  }
  toast(message, tone = "info") {
    return this.request({ op: "toast", message, tone });
  }
  confirm(message, opts) {
    return this.request({ op: "confirm", message }, { deadline: maxDeadline, ...opts });
  }
  event(name, value, opts) {
    return this.request({ op: "event", name, value }, opts);
  }
  emit(name, value) {
    const why = emitRefusal(name, value);
    if (why) throw new BridgeError("refused", why);
    this.send({ t: "emit", name, value });
  }
  bridge(name) {
    return {
      name,
      call: (op, args, opts) => this.request({ op: "bridge", name, call: op, args }, opts)
    };
  }
  async bridges() {
    await this.ready;
    if (this.failed) throw this.failed;
    return [...this.offered ?? []];
  }
  close() {
    this.fail(new BridgeError("closed", "the bridge is closed"));
    this.listeners.clear();
    this.link?.close();
  }
};
var unoffered = (name) => new BridgeError("unoffered", `the host offers no bridge ${JSON.stringify(name)}`);
var attached = /* @__PURE__ */ new WeakMap();
var framed;
function hostOrigin(win, given) {
  const o = given ?? new URLSearchParams(win.location.hash.slice(1)).get("prx-host") ?? "";
  try {
    if (o !== "" && new URL(o).origin === o) return o;
  } catch {
  }
  throw new BridgeError("unreachable", "the frame's address names no host origin (prx-host)");
}
function connect(from, opts = {}) {
  for (let el = from ?? null; el; el = el.parentElement ?? el.getRootNode().host ?? null) {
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
  const nonce = Array.from(
    crypto.getRandomValues(new Uint8Array(12)),
    (b) => b.toString(16).padStart(2, "0")
  ).join("");
  const say = () => win.parent.postMessage({ prx: hello, v: version, nonce }, origin);
  const onMessage = (e) => {
    if (e.source !== win.parent || e.origin !== origin) return;
    if (!isObject(e.data) || e.data.prx !== welcome || e.data.nonce !== nonce) return;
    const port = e.ports[0];
    if (!port) return;
    win.removeEventListener("message", onMessage);
    clearInterval(again);
    clearTimeout(giveUp);
    port.onmessage = (m) => client.receive(m.data);
    const bridges = e.data.bridges ?? [];
    client.connected(
      { send: (m) => port.postMessage(m), close: () => port.close() },
      bridgesRefusal(bridges) ? [] : bridges
    );
  };
  win.addEventListener("message", onMessage);
  const again = setInterval(say, 250);
  const giveUp = setTimeout(() => {
    clearInterval(again);
    win.removeEventListener("message", onMessage);
    client.fail(new BridgeError("unreachable", `no answer from the host at ${origin}`));
  }, opts.handshake ?? 1e4);
  say();
  return client;
}
export {
  connect,
  mountElement
};
