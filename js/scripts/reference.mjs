// Builds the bridge into the reference plugin's bundle (hosttest's
// release, ui/bridge.js): the module its entry imports connect and
// mountElement from, as a plugin's bundle carries what it imports. The
// build is reproducible; test/reference.test.ts fails when the file
// differs from what it builds.
//
//   node scripts/reference.mjs
import { writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

export const target = fileURLToPath(new URL("../../hosttest/release/ui/bridge.js", import.meta.url));

// bridge answers the module's text.
export async function bridge() {
  const out = await build({
    stdin: {
      contents: 'export { connect, mountElement } from "./src/bridge/index.ts";',
      resolveDir: fileURLToPath(new URL("..", import.meta.url)),
      sourcefile: "bridge.ts",
      loader: "ts",
    },
    bundle: true,
    format: "esm",
    target: ["es2022"],
    legalComments: "none",
    logLevel: "warning",
    write: false,
    banner: {
      js: "// The bridge's connect and mountElement, built from js/src/bridge by\n// js/scripts/reference.mjs (npm run reference): edit the source, not this.",
    },
  });
  return out.outputFiles[0].text;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  await writeFile(target, await bridge());
  console.log(`wrote ${target}`);
}
