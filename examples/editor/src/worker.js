// The editor's worker, a classic script the bundle ships beside its entry
// and the element starts with frameWorker: it counts a document's lines
// and words off the page's thread.
self.onmessage = (e) => {
  const { id, text } = e.data ?? {};
  if (typeof text !== "string") return;
  const lines = text.split("\n").length;
  const words = (text.match(/[\p{L}\p{N}]+(?:['’-][\p{L}\p{N}]+)*/gu) ?? []).length;
  self.postMessage({ id, lines, words });
};
