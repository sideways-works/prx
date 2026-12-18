// The editor plugin's UI: its bundle's entry. It defines the plugin's own
// element; in a frame, it mounts the one the host's context names and sets
// each new prop on that same instance.
import { connect, mountElement } from "@sideways-works/prx/bridge";
import { EditorFile, tag } from "./editor.js";
import { load } from "./words.js";

if (!customElements.get(tag)) customElements.define(tag, EditorFile);

if (window.parent !== window) {
  // the frame is the element's alone: no margin, its surface behind it
  const frame = new CSSStyleSheet();
  frame.replaceSync(
    "html { background: var(--surface, Canvas); color-scheme: light dark; } body { margin: 0; }",
  );
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, frame];
  mountElement(connect()).catch(async () => {
    const t = await load(navigator.language).catch(() => (k) => k);
    document.body.textContent = t("unreachable");
  });
}
