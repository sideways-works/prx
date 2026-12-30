import { expect, type Page, test } from "@playwright/test";

const base = Number(process.env.PRX_E2E_PORT ?? 8993);
const hostOrigin = `http://127.0.0.1:${base}`;
const uiOrigin = `http://127.0.0.1:${base + 1}`;

type Seen = {
  calls: { route: string }[];
  navigated: string[];
  emits: [string, unknown][];
  refused: string[];
  aborted: string[];
  bridged: string[];
};

const seen = (page: Page) => page.evaluate(() => (window as unknown as { seen: Seen }).seen);

// report is what the frame found, as its last title.
async function report(page: Page): Promise<Record<string, unknown>> {
  const titles = (await seen(page)).emits.filter(([n]) => n === "title");
  const last = titles.at(-1)?.[1];
  return typeof last === "string" ? JSON.parse(last) : {};
}

test("a sandboxed frame on another origin reaches its host through the bridge alone", async ({
  page,
}) => {
  await page.goto(`${hostOrigin}/e2e/bridge/host.html?ui=${encodeURIComponent(uiOrigin)}`);
  await expect.poll(async () => (await report(page)).done, { timeout: 15_000 }).toBe(true);
  const r = await report(page);
  expect(r).toMatchObject({
    origin: "null",
    props: "README.md",
    read: "# Shop",
    refusedRoute: "refused",
    refusedHref: "refused",
    deadline: "deadline",
    hostFetch: "blocked",
    worker: 42,
  });
  const s = await seen(page);
  expect(s.calls.map((c) => c.route)).toEqual(["files/read", "slow"]);
  expect(s.navigated).toEqual(["/repos/shop"]);
  await expect.poll(async () => (await seen(page)).aborted).toEqual(["slow"]);
  await expect(page.locator("iframe")).toHaveAttribute("style", /height: 321px/);
});

test("a new theme reaches the frame while it runs", async ({ page }) => {
  await page.goto(`${hostOrigin}/e2e/bridge/host.html?ui=${encodeURIComponent(uiOrigin)}`);
  await expect.poll(async () => (await report(page)).done, { timeout: 15_000 }).toBe(true);
  await page.evaluate(() =>
    (window as unknown as { served: { update(c: object): void } }).served.update({ theme: "dark" }),
  );
  await expect.poll(async () => (await report(page)).theme).toBe("dark");
  const frame = page.frameLocator("iframe");
  await expect(frame.locator("html")).toHaveAttribute("data-theme", "dark");
});

test("a frame that names another host reaches none", async ({ page }) => {
  await page.goto(
    `${hostOrigin}/e2e/bridge/host.html?ui=${encodeURIComponent(uiOrigin)}&named=${encodeURIComponent("https://other.example")}`,
  );
  const frame = page.frameLocator("iframe");
  await expect(frame.locator("#out")).toContainText("unreachable", { timeout: 15_000 });
  expect((await seen(page)).calls).toEqual([]);
});

test("a host that expects another origin answers nothing", async ({ page }) => {
  await page.goto(
    `${hostOrigin}/e2e/bridge/host.html?ui=${encodeURIComponent(uiOrigin)}&origin=${encodeURIComponent(uiOrigin)}`,
  );
  const frame = page.frameLocator("iframe");
  await expect(frame.locator("#out")).toContainText("unreachable", { timeout: 15_000 });
  const s = await seen(page);
  expect(s.calls).toEqual([]);
  expect(s.refused.some((w) => w.includes("a hello from null"))).toBe(true);
});

test("the host's named bridges reach a sandboxed frame, offered, unoffered and refused", async ({
  page,
}) => {
  await page.goto(
    `${hostOrigin}/e2e/bridge/host.html?ui=${encodeURIComponent(uiOrigin)}&frame=bridges`,
  );
  await expect.poll(async () => (await report(page)).done, { timeout: 15_000 }).toBe(true);
  expect(await report(page)).toMatchObject({
    offered: ["notes"],
    read: "a",
    unoffered: "unoffered",
    write: "refused",
  });
  const s = await seen(page);
  // the unoffered call never reached the host
  expect(s.bridged).toEqual(["read", "write"]);
  expect(s.calls).toEqual([]);
});
