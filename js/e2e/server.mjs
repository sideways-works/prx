// The browser tests' server: the host's page on one origin, the plugin's
// UI on another, served as a host serves an untrusted bundle (the frame
// policy, nosniff, and CORS for the opaque origin's module loads).
import { readFileSync, statSync } from "node:fs";
import http from "node:http";
import { extname, join, normalize } from "node:path";

const root = new URL("..", import.meta.url).pathname;
const base = Number(process.env.PRX_E2E_PORT ?? 8993);
export const hostOrigin = `http://127.0.0.1:${base}`;
export const uiOrigin = `http://127.0.0.1:${base + 1}`;
const policy =
  "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; connect-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'";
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

function serve(port, headers) {
  return http
    .createServer((req, res) => {
      const path = new URL(req.url ?? "/", "http://x").pathname;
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
serve(base + 1, {
  "content-security-policy": `${policy}; frame-ancestors ${hostOrigin}`,
  "access-control-allow-origin": "*",
  "cache-control": "public, max-age=31536000, immutable",
});
