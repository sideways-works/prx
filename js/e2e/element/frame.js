// The plugin's UI: an element of as many lines as its prop says, mounted
// with mountElement, which tells the host the frame's height.
import { connect, mountElement } from "../../dist/bridge/index.js";

class Lines extends HTMLElement {
  set lines(n) {
    this.replaceChildren(
      ...Array.from({ length: Number(n) }, (_, i) => {
        const p = document.createElement("p");
        p.textContent = `line ${i + 1}`;
        return p;
      }),
    );
  }
}

customElements.define("acme-lines", Lines);
await mountElement(connect());
