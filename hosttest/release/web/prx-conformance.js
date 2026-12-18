// The reference plugin's own element: it shows the data it is handed.
customElements.define(
  "prx-conformance-embed",
  class extends HTMLElement {
    static observedAttributes = ["data"];

    attributeChangedCallback() {
      this.textContent = this.getAttribute("data") ?? "";
    }
  },
);
