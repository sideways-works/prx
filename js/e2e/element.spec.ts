import { expect, type Page, test } from "@playwright/test";

// A plugin's own element mounted framed with framedElements and, in the
// frame, mountElement: the frame's height follows the element's, down as
// well as up.
const base = Number(process.env.PRX_E2E_PORT ?? 8993);
const hostOrigin = `http://127.0.0.1:${base}`;
const uiOrigin = `http://127.0.0.1:${base + 1}`;

const height = (page: Page) =>
  page.locator("iframe").evaluate((f) => (f as HTMLIFrameElement).getBoundingClientRect().height);

// fits says whether the frame shows all of its document and no more.
const fits = (page: Page) =>
  page
    .frameLocator("iframe")
    .locator("html")
    .evaluate(
      (html) =>
        Math.abs(
          Math.ceil(html.getBoundingClientRect().height) -
            (html.ownerDocument.defaultView?.innerHeight ?? 0),
        ) <= 1,
    );

test("the frame grows and shrinks with its element", async ({ page }) => {
  await page.goto(
    `${hostOrigin}/e2e/element/host.html?ui=${encodeURIComponent(uiOrigin)}&lines=12`,
  );
  const frame = page.frameLocator("iframe");
  await expect(frame.locator("p")).toHaveCount(12);
  await expect.poll(() => fits(page)).toBe(true);
  const tall = await height(page);

  await page.evaluate(() => (window as unknown as { lines(n: number): void }).lines(2));
  await expect(frame.locator("p")).toHaveCount(2);
  await expect.poll(() => height(page)).toBeLessThan(tall / 3);
  await expect.poll(() => fits(page)).toBe(true);

  await page.evaluate(() => (window as unknown as { lines(n: number): void }).lines(6));
  await expect(frame.locator("p")).toHaveCount(6);
  await expect.poll(() => height(page)).toBeGreaterThan(tall / 3);
  await expect.poll(() => fits(page)).toBe(true);
});
