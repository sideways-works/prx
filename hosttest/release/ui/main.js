// The reference plugin's own UI: its entry, which loads a chunk and starts
// a worker as a bundle's entry does.
const chunk = import("./chunk.js");
export { chunk };
