import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.PRX_E2E_PORT ?? 8993);

// The browser tests: the bridge between a host's page and a plugin's UI
// in a sandboxed frame on another origin, and the editor example framed
// as a page's element, in each engine. npm run test:browser builds the
// package and the example first; the browsers come from npx playwright
// install.
export default defineConfig({
  testDir: "e2e",
  workers: 1,
  reporter: "list",
  use: { trace: "off" },
  webServer: {
    command: "node e2e/server.mjs",
    url: `http://127.0.0.1:${port}/e2e/bridge/host.html`,
    reuseExistingServer: false,
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "firefox", use: { ...devices["Desktop Firefox"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
});
