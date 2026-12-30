// The bridge's wire: what a plugin's UI and its host say to each other
// over a MessagePort, and the checks both sides make of it. The host
// checks again whatever the UI sends, since the UI is the plugin's own code.
import { safeHref, tagRefusal } from "../check.js";

// Context is what the host tells a plugin's UI about where it runs: the
// plugin, the mount point and its props, who views it (for words, never a
// credential), the language and direction, and the look.
export type Context = {
  plugin: string;
  point?: string;
  props: Record<string, string>;
  caller: { name: string; role: string };
  lang: string;
  dir: "ltr" | "rtl";
  theme: "light" | "dark";
  // tokens are design tokens, by custom property name with its dashes
  tokens: Record<string, string>;
  // element is the plugin's own element the frame holds, with its props:
  // new props come as a new context, set on the same instance
  element?: { tag: string; fields: Record<string, unknown> };
};

// What the UI tells its host without waiting for an answer.
export type Emits = {
  // height is the content's height in CSS pixels, for the frame's size
  height: number;
  // shows says whether the UI has anything to show where it is mounted
  shows: boolean;
  // dirty says whether the UI holds changes not yet saved
  dirty: boolean;
  // title is the UI's own title, for the host's tab or heading
  title: string;
};

export type Tone = "info" | "success" | "warning" | "danger";

// The requests the UI makes, each answered once.
export type Request =
  | { op: "context" }
  | { op: "call"; route: string; body?: unknown }
  | { op: "subscribe"; topic: string }
  | { op: "navigate"; href: string }
  | { op: "toast"; message: string; tone: Tone }
  | { op: "confirm"; message: string }
  | { op: "event"; name: string; value?: unknown }
  | { op: "bridge"; name: string; call: string; args?: unknown };

// Codes say why a request failed: its deadline passed, its caller
// canceled it, the host refused it (a check, or the host's own refusal),
// the host failed it, the host can't be reached, the bridge closed, or
// the host offers no bridge of the name asked.
export type Code =
  | "deadline"
  | "canceled"
  | "refused"
  | "failed"
  | "unreachable"
  | "closed"
  | "unoffered";

export class BridgeError extends Error {
  readonly code: Code;
  constructor(code: Code, message: string) {
    super(message);
    this.name = "BridgeError";
    this.code = code;
  }
}

// Messages on the port, UI to host.
export type Up =
  | { t: "req"; id: number; deadline: number; req: Request }
  | { t: "cancel"; id: number }
  | { t: "unsub"; id: number }
  | { [K in keyof Emits]: { t: "emit"; name: K; value: Emits[K] } }[keyof Emits];

// Messages on the port, host to UI.
export type Down =
  | { t: "res"; id: number; ok: true; value: unknown }
  | { t: "res"; id: number; ok: false; code: Code; message: string }
  | { t: "push"; id: number; data: unknown }
  | { t: "context"; value: Context };

// The handshake's messages on the windows, before the port exists. The
// welcome names the bridges the host offers (bridges); a welcome without
// them, an older host's, offers none. Adding them left the version at 1,
// which every host since the first takes.
export const hello = "prx-bridge-hello";
export const welcome = "prx-bridge-welcome";
export const version = 1;

// The most bridges a host offers one UI.
export const maxBridges = 32;

// The longest a request may wait, and how long it waits when its caller
// names no deadline.
export const maxDeadline = 10 * 60_000;
export const defaultDeadline = 30_000;

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

const isStrings = (v: unknown): v is Record<string, string> =>
  isObject(v) && Object.values(v).every((s) => typeof s === "string");

// routeRefusal says why a route can't be one of the plugin's own: a path
// relative to them, with no scheme, no "." or ".." segment, no empty
// segment and no fragment; a query may follow.
export function routeRefusal(route: unknown): string | undefined {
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
  return undefined;
}

// bridgeNameRefusal says why name can't be a bridge's: lower-case words
// joined by dashes, at most 64 characters.
export function bridgeNameRefusal(name: unknown): string | undefined {
  return typeof name === "string" && name.length <= 64 && /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/.test(name)
    ? undefined
    : `bridge ${JSON.stringify(name)}: lower-case words joined by dashes, at most 64 characters`;
}

// bridgeCallRefusal says why op can't be a call of a bridge: lower-case
// words joined by dots, dashes or underscores, at most 64 characters.
export function bridgeCallRefusal(op: unknown): string | undefined {
  return typeof op === "string" && op.length <= 64 && /^[a-z][a-z0-9]*([._-][a-z0-9]+)*$/.test(op)
    ? undefined
    : `call ${JSON.stringify(op)}: lower-case words joined by dots, dashes or underscores, at most 64 characters`;
}

// bridgesRefusal says what is wrong with the bridges a host offers: at
// most maxBridges names, each a bridge's, named once and outside prx's
// own prefix, "prx-", which prx keeps for names no host offers.
export function bridgesRefusal(names: unknown): string | undefined {
  if (!Array.isArray(names) || names.length > maxBridges)
    return `the bridges offered: a list of at most ${maxBridges} names`;
  for (const n of names) {
    const why = bridgeNameRefusal(n);
    if (why) return why;
    if (n.startsWith("prx-")) return `bridge ${JSON.stringify(n)}: prx keeps the prefix prx-`;
  }
  return new Set(names).size === names.length ? undefined : "the bridges offered: each named once";
}

// hrefRefusal says why the UI may not take the viewer to href: only a path
// in the host's app (not another host's, //…) or an http(s) address.
export function hrefRefusal(href: unknown): string | undefined {
  if (typeof href !== "string" || href.length > 2048) return "an address";
  if (safeHref(href) || (/^http:\/\/[^/\\\s]/.test(href) && !/[\\\0\r\n\t ]/.test(href)))
    return undefined;
  return `address ${JSON.stringify(href)}: a path in the app or an http(s) address`;
}

const tones = new Set<string>(["info", "success", "warning", "danger"]);
const words = (v: unknown, max: number) => typeof v === "string" && v.length > 0 && v.length <= max;

// requestRefusal says what is wrong with a request, or undefined.
export function requestRefusal(r: unknown): string | undefined {
  if (!isObject(r)) return "a request";
  switch (r.op) {
    case "context":
      return undefined;
    case "call":
      return routeRefusal(r.route);
    case "subscribe":
      return words(r.topic, 256) ? undefined : "a topic";
    case "navigate":
      return hrefRefusal(r.href);
    case "toast":
      return words(r.message, 500) && tones.has(String(r.tone))
        ? undefined
        : "a toast's words and tone";
    case "confirm":
      return words(r.message, 500) ? undefined : "a question's words";
    case "event":
      return typeof r.name === "string" &&
        /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/.test(r.name) &&
        r.name.length <= 64
        ? undefined
        : "an event's name: lower-case words joined by dashes";
    case "bridge":
      return bridgeNameRefusal(r.name) ?? bridgeCallRefusal(r.call);
    default:
      return `no request ${JSON.stringify(r.op)}`;
  }
}

// emitRefusal says what is wrong with an emitted value, or undefined.
export function emitRefusal(name: unknown, value: unknown): string | undefined {
  switch (name) {
    case "height":
      return typeof value === "number" && Number.isFinite(value) && value >= 0 && value <= 100_000
        ? undefined
        : "a height in CSS pixels, from 0 to 100000";
    case "shows":
    case "dirty":
      return typeof value === "boolean" ? undefined : `${name}: true or false`;
    case "title":
      return typeof value === "string" && value.length <= 200
        ? undefined
        : "a title of 200 characters at most";
    default:
      return `no event ${JSON.stringify(name)}`;
  }
}

// contextRefusal says what is wrong with a context, or undefined.
export function contextRefusal(c: unknown): string | undefined {
  if (!isObject(c)) return "a context";
  if (typeof c.plugin !== "string" || typeof c.lang !== "string")
    return "a context's plugin and language";
  if (c.dir !== "ltr" && c.dir !== "rtl") return "a context's direction";
  if (c.theme !== "light" && c.theme !== "dark") return "a context's theme";
  if (!isStrings(c.props) || !isStrings(c.tokens)) return "a context's props and tokens";
  if (!isObject(c.caller) || typeof c.caller.name !== "string" || typeof c.caller.role !== "string")
    return "a context's caller";
  if (c.element !== undefined) {
    if (!isObject(c.element) || typeof c.element.tag !== "string" || !isObject(c.element.fields))
      return "a context's element: its tag and fields";
    const why = tagRefusal(c.element.tag);
    if (why) return why;
  }
  return undefined;
}

// upRefusal checks a message from the UI as the host reads it.
export function upRefusal(m: unknown): string | undefined {
  if (!isObject(m)) return "a message";
  switch (m.t) {
    case "req":
      // the request itself is checked where it is answered, with its id
      return Number.isSafeInteger(m.id) && typeof m.deadline === "number" && isObject(m.req)
        ? undefined
        : "a request's id, deadline and body";
    case "cancel":
    case "unsub":
      return Number.isSafeInteger(m.id) ? undefined : "an id";
    case "emit":
      return emitRefusal(m.name, m.value);
    default:
      return "a message";
  }
}

export { isObject };
