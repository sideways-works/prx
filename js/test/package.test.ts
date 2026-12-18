import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

// The build is tsc alone, which keeps import paths as written: a relative
// import names its .js file, or Node and a bundler can't load the package.
it("imports its own modules by their .js files", () => {
  const src = join(import.meta.dirname, "..", "src");
  for (const f of readdirSync(src, { recursive: true, encoding: "utf8" })) {
    if (!f.endsWith(".ts")) continue;
    const text = readFileSync(join(src, f), "utf8");
    for (const m of text.matchAll(/from "(\.[^"]*)"/g)) expect(m[1], f).toMatch(/\.js$/);
  }
});
