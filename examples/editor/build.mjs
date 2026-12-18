// Builds the editor's bundle into ui/, the plugin's release files a host
// serves by digest: the entry (main.js), the chunks it loads as it needs
// them (chunk-<hash>.js), its worker (worker.js, a classic script) and its
// words (locales/<lang>.json). Then it writes the manifest's ui key, the
// bundle's files each with its SHA-256, at the end of manifest.yaml. The
// build is reproducible: with --check it fails when manifest.yaml doesn't
// list the bundle it builds, as CI checks.
//
//   node build.mjs [--check]
import { createHash } from "node:crypto";
import { mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { build } from "esbuild";

const check = process.argv.includes("--check");
const ui = "ui";
const entry = "ui/main.js";

const languages = (await readdir("src/locales"))
  .filter((f) => f.endsWith(".json"))
  .map((f) => f.slice(0, -".json".length))
  .sort();

await rm(ui, { recursive: true, force: true });

const common = {
  bundle: true,
  minify: true,
  target: ["es2022"],
  legalComments: "eof",
  logLevel: "warning",
  // the bridge's source, so the example builds without js/'s build; a
  // plugin of its own drops it and uses the published package
  conditions: ["source"],
};

await build({
  ...common,
  entryPoints: { main: "src/main.js" },
  outdir: ui,
  format: "esm",
  splitting: true,
  chunkNames: "chunk-[hash]",
  define: { PRX_LANGUAGES: JSON.stringify(languages) },
});

// a sandboxed frame starts a worker from its script's text alone, so the
// worker is one classic script, with nothing to import
await build({ ...common, entryPoints: { worker: "src/worker.js" }, outdir: ui, format: "iife" });

await mkdir(join(ui, "locales"), { recursive: true });
for (const lang of languages) {
  const words = JSON.parse(await readFile(`src/locales/${lang}.json`, "utf8"));
  await writeFile(join(ui, "locales", `${lang}.json`), `${JSON.stringify(words)}\n`);
}

async function files(dir) {
  const all = [];
  for (const e of await readdir(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) all.push(...(await files(p)));
    else all.push(p);
  }
  return all;
}

const listed = [];
for (const p of await files(ui)) {
  const sum = createHash("sha256")
    .update(await readFile(p))
    .digest("hex");
  listed.push({ path: p.split("\\").join("/"), sum });
}
listed.sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));

const block = [
  "ui:",
  "  bundle:",
  `    entry: ${entry}`,
  "    files:",
  ...listed.map((f) => `      - {path: ${f.path}, sha256: ${f.sum}}`),
  "",
].join("\n");

const manifest = await readFile("manifest.yaml", "utf8");
const at = manifest.search(/^ui:/m);
const next = `${at < 0 ? manifest : manifest.slice(0, at)}${block}`;
if (check && next !== manifest) {
  console.error("manifest.yaml doesn't list the bundle this build makes: run npm run build");
  process.exit(1);
}
if (!check) await writeFile("manifest.yaml", next);
// a bundle needs every language describe names: plugin.Bundle in main.go
// lists the same, and its test reads src/locales
console.log(`${listed.length} files in ${ui}, languages ${languages.join(", ")}`);
