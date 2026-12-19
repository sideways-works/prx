// The browser tests' server: the host's page on one origin, the plugin's
// UI on another, served as a host serves an untrusted bundle (the frame
// policy, nosniff, and CORS for the opaque origin's module loads). The
// UI's origin also serves the editor example's bundle as a host does once
// it installed the plugin: under its digest, the files its manifest lists
// alone, each of its listed SHA-256, and the frame document at its root;
// and the reference plugin's bundle under /reference/.
import { createHash } from "node:crypto";
import { readFileSync, statSync } from "node:fs";
import http from "node:http";
import { extname, join, normalize } from "node:path";
import { framePolicyFor } from "../dist/bridge/policy.js";

const root = new URL("..", import.meta.url).pathname;
const base = Number(process.env.PRX_E2E_PORT ?? 8993);
export const hostOrigin = `http://127.0.0.1:${base}`;
export const uiOrigin = `http://127.0.0.1:${base + 1}`;
const types = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".json": "application/json", ".css": "text/css" };

// file answers a path under the package's dist and e2e folders, else nothing.
function file(path) {
  const p = normalize(decodeURIComponent(path)).replace(/^\/+/, "");
  if (p.startsWith("..") || !/^(dist|e2e)\//.test(p)) return undefined;
  try {
    if (!statSync(join(root, p)).isFile()) return undefined;
    return readFileSync(join(root, p));
  } catch {
    return undefined;
  }
}

const editor = join(root, "../examples/editor");
const sha256 = (b) => createHash("sha256").update(b).digest("hex");
// escape is Go's html.EscapeString, as prx.FrameDocument writes the entry.
const escape = (s) =>
  s.replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&#34;", "'": "&#39;" })[c],
  );

// bundle reads the editor's manifest: its entry, its files and its digest,
// as plugmanifest's Bundle.Digest names it.
function bundle() {
  let text;
  try {
    text = readFileSync(join(editor, "manifest.yaml"), "utf8");
  } catch {
    return undefined;
  }
  const entry = /^ {4}entry: (\S+)$/m.exec(text)?.[1];
  const files = new Map(
    [...text.matchAll(/^ {6}- \{path: ([^,]+), sha256: ([0-9a-f]{64})\}$/gm)].map((m) => [m[1], m[2]]),
  );
  const list = [...files]
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([p, sum]) => `${sum}  ${p}\n`)
    .join("");
  return { entry, files, digest: sha256(list) };
}

// bundled answers a path under the editor bundle's digest, else nothing.
function bundled(path) {
  const b = bundle();
  const m = /^\/([0-9a-f]{64})\/(.*)$/.exec(path);
  if (!b || !m || m[1] !== b.digest) return undefined;
  if (m[2] === "")
    return {
      type: "text/html",
      body: Buffer.from(
        `<!doctype html><html><head><meta charset="utf-8"><script type="module" src="${escape(b.entry ?? "")}"></script></head><body></body></html>\n`,
      ),
    };
  const sum = b.files.get(m[2]);
  if (!sum) return undefined;
  let body;
  try {
    body = readFileSync(join(editor, m[2]));
  } catch {
    return undefined;
  }
  if (sha256(body) !== sum) return undefined;
  return { type: types[extname(m[2])], body };
}

const release = join(root, "../hosttest/release");

// reference answers a path under /reference/: the reference plugin's
// bundle (hosttest's release, ui/), and at the root its frame document.
function reference(path) {
  const m = /^\/reference\/(.*)$/.exec(path);
  if (!m) return undefined;
  if (m[1] === "")
    return {
      type: "text/html",
      body: Buffer.from(
        '<!doctype html><html><head><meta charset="utf-8"><script type="module" src="ui/main.js"></script></head><body></body></html>\n',
      ),
    };
  const p = normalize(decodeURIComponent(m[1]));
  if (!p.startsWith("ui/")) return undefined;
  try {
    return { type: types[extname(p)], body: readFileSync(join(release, p)) };
  } catch {
    return undefined;
  }
}

function serve(port, headers, own = () => undefined) {
  return http
    .createServer((req, res) => {
      const path = new URL(req.url ?? "/", "http://x").pathname;
      const served = own(path);
      if (served) {
        res.writeHead(200, { "content-type": served.type, "x-content-type-options": "nosniff", ...headers });
        res.end(served.body);
        return;
      }
      const body = file(path);
      if (!body) {
        res.writeHead(404).end();
        return;
      }
      res.writeHead(200, { "content-type": types[extname(path)] ?? "application/octet-stream", "x-content-type-options": "nosniff", ...headers });
      res.end(body);
    })
    .listen(port, "127.0.0.1");
}

serve(base, { "content-security-policy": `frame-src ${uiOrigin}` });
serve(
  base + 1,
  {
    "content-security-policy": framePolicyFor(uiOrigin, hostOrigin),
    "access-control-allow-origin": "*",
    "cache-control": "public, max-age=31536000, immutable",
  },
  (path) => bundled(path) ?? reference(path),
);
