// @vitest-environment node
import { readFile } from "node:fs/promises";
import { expect, it } from "vitest";

type Script = { bridge(): Promise<string>; target: string };

// The reference plugin's entry imports the bridge from its own bundle
// (hosttest's release, ui/bridge.js), built from src by npm run reference.
it("the reference plugin's bundle carries the bridge as src builds it", async () => {
  const script = new URL("../scripts/reference.mjs", import.meta.url).href;
  const { bridge, target } = (await import(/* @vite-ignore */ script)) as Script;
  expect(await readFile(target, "utf8"), "run npm run reference").toBe(await bridge());
});
