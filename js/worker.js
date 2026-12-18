// prx's worker: the page fetches and compiles a plugin's WebAssembly and
// posts the module in with the address of Go's wasm_exec.js from the same
// build; this script loads it, runs the module, and answers the page's
// calls through prxPlugin.call. The plugin's own pushes reach prxPush, and
// prxReady says it takes calls. A failure, at any step or later, is posted
// back with its stage. Serve it from the host's own origin with the policy
// default-src 'none'; script-src 'self' 'wasm-unsafe-eval'.

let started = false;
self.prxPush = (id, out) => postMessage({ push: id, out });
self.onmessageerror = () => postMessage({ failed: "the module didn't arrive", stage: "post" });
self.onmessage = (e) => {
  const m = e.data || {};
  if (m.module && !started) {
    started = true;
    let t = performance.now();
    try {
      importScripts(m.exec);
    } catch (err) {
      postMessage({ failed: String(err), stage: "exec" });
      return;
    }
    postMessage({ mark: "wasm_exec.js", ms: Math.round(performance.now() - t) });
    let go;
    try {
      go = new Go();
    } catch (err) {
      postMessage({ failed: String(err), stage: "exec" });
      return;
    }
    self.prxReady = () => postMessage({ ready: true });
    t = performance.now();
    WebAssembly.instantiate(m.module, go.importObject).then(
      (inst) => {
        postMessage({ mark: "instantiated", ms: Math.round(performance.now() - t) });
        go.run(inst).then(
          () => postMessage({ exited: true }),
          (err) => postMessage({ failed: String(err), stage: "died" }),
        );
      },
      (err) => postMessage({ failed: String(err), stage: "compile" }),
    );
    return;
  }
  if (typeof m.call === "string") {
    if (!self.prxPlugin) {
      postMessage({ failed: "the plugin's program isn't running", stage: "died" });
      return;
    }
    let out;
    const t = performance.now();
    try {
      out = self.prxPlugin.call(m.call);
    } catch (err) {
      postMessage({ failed: String(err), stage: "died" });
      return;
    }
    postMessage({ id: m.id, out, ms: Math.round(performance.now() - t) });
  }
};
