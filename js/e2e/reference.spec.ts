import { expect, test } from "@playwright/test";

// The reference plugin's bundle framed as a host frames it: its entry
// mounts the card the host's context names, which shows its props and
// sends its event to the page.
const base = Number(process.env.PRX_E2E_PORT ?? 8993);
const hostOrigin = `http://127.0.0.1:${base}`;
const uiOrigin = `http://127.0.0.1:${base + 1}`;

type Seen = { events: [string, unknown][] };

test("the reference plugin's entry mounts its card in the frame", async ({ page }) => {
  await page.goto(`${hostOrigin}/e2e/reference/host.html?ui=${encodeURIComponent(uiOrigin)}`);
  const card = page.frameLocator("iframe").locator("prx-conformance-card");
  await expect(card).toHaveText("Count: 2", { timeout: 15_000 });

  await page.evaluate(() => (window as unknown as { count(n: number): void }).count(3));
  await expect(card).toHaveText("Count: 3");

  await card.click();
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { seen: Seen }).seen.events))
    .toEqual([["change", 4]]);
});
