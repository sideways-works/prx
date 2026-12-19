// The reference plugin's own UI: its entry defines its elements, loads a
// chunk and starts a worker as a bundle's entry does. In its frame, it
// mounts the element the host's context names.
import { connect, mountElement } from "./bridge.js";

const chunk = import("./chunk.js");

// The card shows its title and count, set as properties, and sends a
// change when pressed.
class Card extends HTMLElement {
  #title = "";
  #count = 0;
  set title(v) {
    this.#title = String(v);
    this.#draw();
  }
  get title() {
    return this.#title;
  }
  set count(v) {
    this.#count = Number(v);
    this.#draw();
  }
  get count() {
    return this.#count;
  }
  connectedCallback() {
    this.#draw();
    this.addEventListener("click", () =>
      this.dispatchEvent(new CustomEvent("prx-event", { bubbles: true, detail: { name: "change", value: this.#count + 1 } })),
    );
  }
  #draw() {
    this.textContent = `${this.#title}: ${this.#count}`;
  }
}

if (!customElements.get("prx-conformance-card")) customElements.define("prx-conformance-card", Card);

// The panel, which the host mounts at its records' panel point, shows the
// item it was handed.
class Panel extends HTMLElement {
  #item = "";
  set item(v) {
    this.#item = String(v);
    this.textContent = this.#item;
  }
  get item() {
    return this.#item;
  }
}

if (!customElements.get("prx-conformance-panel")) customElements.define("prx-conformance-panel", Panel);

// Framed, the host reaches the element through the bridge alone; in a page
// that trusts the plugin, the host mounts the element itself.
if (window.parent !== window) mountElement(connect()).catch(() => {});

export { chunk };
