// The plugin's UI in its sandboxed frame: it reaches its host through the
// bridge alone and reports what it found to the host as its title.
import { connect, frameWorker } from "../../dist/bridge/index.js";

const out = {};
const report = (host) => host.emit("title", JSON.stringify(out).slice(0, 200));
const host = connect(undefined, { handshake: 3000 });
host.onContext((c) => {
  document.documentElement.dataset.theme = c.theme;
  out.theme = c.theme;
  report(host);
});

// the named bridges' run, when the host's page asks for it
async function bridges() {
  out.offered = await host.bridges();
  out.read = (await host.bridge("notes").call("read", { id: "a" })).id;
  out.unoffered = await host
    .bridge("search")
    .call("read")
    .then(
      () => "sent",
      (e) => e.code,
    );
  out.write = await host
    .bridge("notes")
    .call("write", { id: "a" })
    .then(
      () => "sent",
      (e) => e.code,
    );
  out.done = true;
}

// the bridge's run: the context, the routes, the checks and a worker
async function routes() {
  const c = await host.context();
  out.origin = self.origin;
  out.props = c.props.path;
  out.read = (await host.call("files/read", { path: c.props.path })).text;
  out.refusedRoute = await host.call("../admin").then(
    () => "sent",
    (e) => e.code,
  );
  out.refusedHref = await host.navigate("javascript:alert(1)").then(
    () => "sent",
    (e) => e.code,
  );
  await host.navigate("/repos/shop");
  out.deadline = await host.call("slow", null, { deadline: 100 }).then(
    () => "sent",
    (e) => e.code,
  );
  const named = new URLSearchParams(location.hash.slice(1)).get("prx-host");
  out.hostFetch = await fetch(`${named}/e2e/bridge/host.html`).then(
    () => "reached",
    () => "blocked",
  );
  const w = await frameWorker(new URL("./worker.js", import.meta.url));
  out.worker = await new Promise((r) => {
    w.onmessage = (e) => r(e.data);
    w.postMessage(21);
  });
  host.emit("height", 321);
  out.done = true;
}

try {
  await (location.search.includes("bridges") ? bridges() : routes());
} catch (e) {
  out.error = `${e.code ?? ""} ${e.message}`;
}
document.getElementById("out").textContent = JSON.stringify(out);
report(host);
