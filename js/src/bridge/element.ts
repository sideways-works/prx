// The plugin's own elements across the bridge. In the host's page,
// framedElements mounts each in a sandboxed frame on the UI's origin and
// passes it new props as a new context; in the frame, mountElement makes
// the element once and sets the props that changed on that same instance,
// so whatever it holds (a document, a cursor, an undo history) stays.
import type { Elements, Mounted } from "../render.js";
import { type Handlers, type Served, serve } from "./host.js";
import type { Host } from "./ui.js";
import type { Context } from "./wire.js";

export type FramedOptions = {
  // src is the address of the frame document at the bundle's root, on the
  // UI's own origin
  src: string;
  // handlers answer the UI; event and emit are the frame's own
  handlers: Omit<Handlers, "event">;
  // context is the page's, without the element
  context: Omit<Context, "element">;
  // label names a frame for a screen reader
  label?: (tag: string) => string;
};

// FramedElements mounts the plugin's own elements framed, and tells every
// frame it mounted a new page context with update, such as another theme
// or language: the frames stay, and so does what their elements hold.
export type FramedElements = Elements & {
  update(next: Partial<Omit<Context, "element">>): void;
};

// framedElements mounts each of the plugin's own elements in a frame
// sandboxed with allow-scripts alone, which reaches the page through the
// bridge alone; the frame's height follows the UI's.
export function framedElements(opts: FramedOptions): FramedElements {
  let context = { ...opts.context };
  const live = new Set<Served>();
  const mount = (
    tag: string,
    fields: Record<string, unknown>,
    send: (name: string, value: unknown) => void,
  ): Mounted => {
    const frame = document.createElement("iframe");
    frame.setAttribute("sandbox", "allow-scripts");
    frame.title = opts.label?.(tag) ?? tag;
    frame.style.border = "0";
    frame.style.width = "100%";
    let current = { ...fields };
    const served = serve(
      {
        ...opts.handlers,
        event: (name, value) => send(name, value),
        emit: (name, value) => {
          if (name === "height") frame.style.height = `${value}px`;
          opts.handlers.emit?.(name, value);
        },
      },
      { ...context, element: { tag, fields: current } },
      { frame, origin: "null" },
    );
    live.add(served);
    const url = new URL(opts.src);
    url.hash = `prx-host=${encodeURIComponent(location.origin)}`;
    frame.src = url.href;
    return {
      el: frame,
      set: (changed) => {
        current = { ...current, ...changed };
        for (const [k, v] of Object.entries(changed)) if (v === undefined) delete current[k];
        served.update({ element: { tag, fields: current } });
      },
      close: () => {
        live.delete(served);
        served.close();
      },
    };
  };
  return Object.assign(mount, {
    update: (next: Partial<Omit<Context, "element">>) => {
      const { element: _, ...rest } = next as Partial<Context>;
      context = { ...context, ...rest };
      for (const s of live) s.update(rest);
    },
  });
}

// mountElement makes the element the frame's context names, sets its
// props as properties, and sets on the same instance the props each new
// context changes. Its prx-event events, whose detail is {name, value},
// go to the page, and the document's height to the frame, as it grows and
// as it shrinks. It answers the element, or undefined when the context
// names none.
export async function mountElement(
  host: Host,
  root: HTMLElement = document.body,
): Promise<HTMLElement | undefined> {
  const ctx = await host.context();
  if (!ctx.element) return undefined;
  const { tag } = ctx.element;
  await customElements.whenDefined(tag);
  const el = document.createElement(tag);
  let last: Record<string, string> = {};
  const set = (fields: Record<string, unknown>) => {
    const next: Record<string, string> = {};
    for (const [k, v] of Object.entries(fields)) {
      next[k] = JSON.stringify(v) ?? "";
      if (next[k] !== last[k]) (el as unknown as Record<string, unknown>)[k] = v;
    }
    last = next;
  };
  set(ctx.element.fields);
  host.onContext((c) => {
    if (c.element?.tag === tag) set(c.element.fields);
  });
  el.addEventListener("prx-event", (e) => {
    const d = (e as CustomEvent<{ name?: unknown; value?: unknown }>).detail;
    if (d && typeof d.name === "string") void host.event(d.name, d.value).catch(() => {});
  });
  root.append(el);
  // The height is the document's own box, its body and margins: the
  // root's scrollHeight never falls below the frame's own height, so a
  // frame sized by it could grow but never shrink.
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
