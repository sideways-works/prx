import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { expect, type Frame, type Page, test } from "@playwright/test";

// The editor example, a CodeMirror 6 bundle of an entry, chunks and a
// worker, framed on the bundle's origin under prx's frame policy and drawn
// as a page's element through the browser client's mount.
const base = Number(process.env.PRX_E2E_PORT ?? 8993);
const hostOrigin = `http://127.0.0.1:${base}`;
const uiOrigin = `http://127.0.0.1:${base + 1}`;

// digest is the bundle's, as the example's manifest lists it.
function digest(): string {
  const text = readFileSync(
    new URL("../../examples/editor/manifest.yaml", import.meta.url),
    "utf8",
  );
  const files = [...text.matchAll(/^ {6}- \{path: ([^,]+), sha256: ([0-9a-f]{64})\}$/gm)];
  const list = files
    .map((m) => [m[1] ?? "", m[2] ?? ""] as const)
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([p, sum]) => `${sum}  ${p}\n`)
    .join("");
  return createHash("sha256").update(list).digest("hex");
}

type Seen = {
  reads: string[];
  writes: { path: string; text: string }[];
  emits: [string, unknown][];
  events: { key: string; action: string; value: string; values: Record<string, string> }[];
  refused: string[];
  loads: number;
};

type Host = Window & {
  seen: Seen;
  firstFrame: HTMLIFrameElement;
  patch(ops: unknown[]): void;
  editorNode(fields: Record<string, { v: unknown }>): unknown;
  theme(t: "light" | "dark"): void;
};

type View = {
  state: {
    doc: { toString(): string };
    selection: { main: { anchor: number; head: number } };
    readOnly: boolean;
    facet(f: unknown): unknown;
  };
  focus(): void;
  constructor: { darkTheme: unknown };
};

type Framed = Window & { violations: string[]; mark?: number };

const seen = (page: Page) => page.evaluate(() => (window as unknown as Host).seen);

// violations are the policy's refusals each frame heard, and what the
// console said of them.
const consoleSaid: string[] = [];

test.beforeEach(async ({ page }) => {
  consoleSaid.length = 0;
  page.on("console", (m) => {
    if (/content.security.policy|refused to/i.test(m.text())) consoleSaid.push(m.text());
  });
  await page.addInitScript(() => {
    const w = window as unknown as Framed;
    w.violations = [];
    window.addEventListener("securitypolicyviolation", (e) =>
      w.violations.push(`${e.effectiveDirective} ${e.blockedURI}`),
    );
  });
  await page.goto(
    `${hostOrigin}/e2e/editor/host.html?src=${encodeURIComponent(`${uiOrigin}/${digest()}/`)}`,
  );
  await expect(page.frameLocator("iframe").locator(".cm-content")).toContainText("A small shop.", {
    timeout: 15_000,
  });
});

// editor is the frame the editor runs in.
function editor(page: Page): Frame {
  const f = page.frames().find((f) => f.url().startsWith(`${uiOrigin}/`));
  if (!f) throw new Error("no frame on the bundle's origin");
  return f;
}

// held is what the editor holds: its document, selection and font size.
const held = (f: Frame) =>
  f.evaluate(() => {
    const el = document.querySelector("prx-editor-file") as HTMLElement & { view: View };
    const { state } = el.view;
    return {
      doc: state.doc.toString(),
      anchor: state.selection.main.anchor,
      head: state.selection.main.head,
      readOnly: state.readOnly,
      fontSize: getComputedStyle(el).getPropertyValue("--editor-font-size").trim(),
    };
  });

async function clean(page: Page) {
  for (const f of page.frames())
    expect(await f.evaluate(() => (window as unknown as Framed).violations)).toEqual([]);
  expect(consoleSaid).toEqual([]);
}

test("the editor reads its file and saves edits through the host", async ({ page }) => {
  expect((await seen(page)).reads).toEqual(["README.md"]);
  await page.frameLocator("iframe").locator(".cm-content").click();
  await page.keyboard.press("Control+End");
  await page.keyboard.type("Open daily.");
  await expect.poll(async () => (await seen(page)).emits).toContainEqual(["dirty", true]);
  expect((await seen(page)).events).toContainEqual({
    key: "root/box/editor",
    action: "@dirty",
    value: "true",
    values: { event: "dirty" },
  });

  await page.keyboard.press("Control+s");
  await expect
    .poll(async () => (await seen(page)).writes)
    .toEqual([{ path: "README.md", text: "# Shop\n\nA small shop.\nOpen daily." }]);
  await expect.poll(async () => (await seen(page)).emits).toContainEqual(["dirty", false]);
  expect((await seen(page)).emits).toContainEqual(["title", "README.md"]);
  await clean(page);
});

test("what the editor holds survives patches of its props and its siblings", async ({ page }) => {
  const f = editor(page);
  const ed = page.frameLocator("iframe").locator(".cm-content");
  await ed.click();
  await page.keyboard.press("Control+End");
  await page.keyboard.type("Open daily.");
  const one = await held(f);
  // a pause starts a new undo event
  await page.waitForTimeout(800);
  await page.keyboard.type(" Closed on Sundays.");
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("Shift+ArrowLeft");
  await page.keyboard.press("Shift+ArrowLeft");
  const before = await held(f);
  expect(before.anchor - before.head).toBe(2);
  await f.evaluate(() => {
    (window as unknown as Framed).mark = 1;
  });

  const fields = (fontSize: number, readOnly: boolean) => ({
    repo: { v: "shop" },
    path: { v: "README.md" },
    readOnly: { v: readOnly },
    fontSize: { v: fontSize },
  });
  const patch = (fontSize: number, readOnly: boolean, title: string) => {
    const ops: unknown[] = [
      {
        op: "replace",
        key: "root/box/editor",
        node: { ...editorNode, p: { ...editorNode.p, fields: fields(fontSize, readOnly) } },
      },
      {
        op: "replace",
        key: "root/title",
        node: { k: "root/title", t: "heading", p: { text: { v: title } } },
      },
    ];
    return page.evaluate((ops) => (window as unknown as Host).patch(ops), ops);
  };
  await patch(20, true, "README.md, read only");
  await expect.poll(async () => (await held(f)).fontSize).toBe("20px");
  await expect.poll(async () => (await held(f)).readOnly).toBe(true);
  await expect(page.locator("[data-prx-key='root/title']")).toContainText("read only");
  await patch(16, false, "README.md, edited");
  await expect.poll(async () => (await held(f)).readOnly).toBe(false);
  await expect(page.locator("[data-prx-key='root/title']")).toContainText("edited");

  const after = await held(f);
  expect(after).toMatchObject({
    doc: before.doc,
    anchor: before.anchor,
    head: before.head,
    fontSize: "16px",
  });
  // the same frame, never loaded again
  expect(await f.evaluate(() => (window as unknown as Framed).mark)).toBe(1);
  expect(
    await page.evaluate(() => {
      const w = window as unknown as Host;
      return [
        document.querySelectorAll("iframe").length,
        document.querySelector("iframe") === w.firstFrame,
        w.seen.loads,
      ];
    }),
  ).toEqual([1, true, 1]);
  expect((await seen(page)).reads).toEqual(["README.md"]);

  // the undo history is the one typed: undo takes back the last edit, then the first
  await f.evaluate(() =>
    (document.querySelector("prx-editor-file") as HTMLElement & { view: View }).view.focus(),
  );
  await page.keyboard.press("Control+z");
  await expect.poll(async () => (await held(f)).doc).toBe(one.doc);
  await page.keyboard.press("Control+z");
  await expect.poll(async () => (await held(f)).doc).toBe("# Shop\n\nA small shop.\n");
  await page.keyboard.press("Control+Shift+z");
  await expect.poll(async () => (await held(f)).doc).toBe(one.doc);
  await clean(page);
});

// the element's node as the host's page draws it first
const editorNode = {
  k: "root/box/editor",
  t: "element",
  p: { name: "prx-editor-file", text: { v: "README.md" }, on: "@dirty" },
};

test("a new theme reaches the editor without loading its frame again", async ({ page }) => {
  const f = editor(page);
  await f.evaluate(() => {
    (window as unknown as Framed).mark = 1;
  });
  const look = () =>
    f.evaluate(() => {
      const el = document.querySelector("prx-editor-file") as HTMLElement & { view: View };
      const cm = el.shadowRoot?.querySelector(".cm-editor") as HTMLElement;
      return {
        theme: document.documentElement.dataset.theme,
        surface: document.documentElement.style.getPropertyValue("--surface"),
        background: getComputedStyle(cm).backgroundColor,
        dark: el.view.state.facet(el.view.constructor.darkTheme),
      };
    });
  expect(await look()).toEqual({
    theme: "light",
    surface: "rgb(255, 255, 255)",
    background: "rgb(255, 255, 255)",
    dark: false,
  });
  await page.evaluate(() => (window as unknown as Host).theme("dark"));
  await expect.poll(look).toEqual({
    theme: "dark",
    surface: "rgb(22, 24, 28)",
    background: "rgb(22, 24, 28)",
    dark: true,
  });
  expect(await f.evaluate(() => (window as unknown as Framed).mark)).toBe(1);
  expect((await seen(page)).loads).toBe(1);
  await clean(page);
});

test("the bundle's chunks and its worker load under the frame policy", async ({ page }) => {
  const f = editor(page);
  const status = page.frameLocator("iframe").locator(".status");
  // the worker's counts
  await expect(status).toContainText("4 lines");
  await expect(status).toContainText("4 words");
  const loaded = await f.evaluate(() =>
    performance
      .getEntriesByType("resource")
      .map((e) => new URL(e.name).pathname.split("/").slice(2).join("/")),
  );
  expect(loaded).toEqual(
    expect.arrayContaining(["ui/main.js", "ui/worker.js", "ui/locales/en.json"]),
  );
  expect(loaded.some((p) => /^ui\/chunk-[A-Z0-9]+\.js$/.test(p))).toBe(true);
  // the markdown language, a chunk of its own, draws the heading
  const heading = await f.evaluate(() => {
    const el = document.querySelector("prx-editor-file") as HTMLElement;
    const line = el.shadowRoot?.querySelector(".cm-line span") as HTMLElement | null;
    return line ? getComputedStyle(line).fontWeight : "";
  });
  expect(heading).toBe("700");
  await clean(page);
});

// The editor takes its frame's whole width, on a phone as on a desktop,
// and the frame its whole height: nothing of the frame is left empty and
// nothing of the editor is cut off.
for (const width of [390, 1280]) {
  test(`the editor fills its frame at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const f = editor(page);
    const frame = await page.locator("iframe").evaluate((el) => el.getBoundingClientRect());
    await expect.poll(() => f.evaluate(() => innerWidth)).toBe(Math.round(frame.width));
    const inside = await f.evaluate(() => {
      const el = document.querySelector("prx-editor-file") as HTMLElement;
      const cm = el.shadowRoot?.querySelector(".cm-editor") as HTMLElement;
      return {
        frame: { width: innerWidth, height: innerHeight },
        element: el.getBoundingClientRect().width,
        editor: cm.getBoundingClientRect().width,
        content: Math.ceil(document.documentElement.getBoundingClientRect().height),
      };
    });
    expect(inside.element).toBe(inside.frame.width);
    expect(inside.editor).toBe(inside.frame.width);
    expect(Math.abs(inside.content - inside.frame.height)).toBeLessThanOrEqual(1);
  });
}
