import { defineConfig, devices } from "@playwright/test";

/**
 * End-to-end suite (Phase 7 Part A, ARCHITECTURE D45). It drives the real stack: the Go API
 * in Docker and a production build of the Next.js app, which it builds and starts itself on port 3100
 * (never :3000, which belongs to a developer's `npm run dev`; the API must list
 * http://localhost:3100 in CORS_ALLOWED_ORIGINS, see backend/.env.example). Accounts are throwaway `e2e-*@example.test` users
 * made by `cybercompass cybercompass:e2e-users` and purged after the run.
 *
 *   npm run e2e                 Edge locally (no browser download)
 *   E2E_CHANNEL= npm run e2e    Playwright's bundled Chromium (CI)
 *   E2E_BASE_URL=http://localhost:3000 npm run e2e   a server you already run (no build, no start)
 */
const baseURL = process.env.E2E_BASE_URL ?? "http://localhost:3100";
const channel = process.env.E2E_CHANNEL ?? "msedge";
const browser = channel ? { channel } : {};

// E2E_STORAGE=1: the stack runs on local storage (the compose `storage` profile); the CSP lets the browser
// load uploads from it and PUT package parts to it (e2e/storage.spec.ts, DEPLOYMENT_GCP "Test uploads locally").
const storageCsp: Record<string, string> = process.env.E2E_STORAGE
  ? { CSP_MEDIA_ORIGIN: "http://localhost:9000", CSP_TRANSFERS_ORIGIN: "http://localhost:9000" }
  : {};

export default defineConfig({
  testDir: "./e2e",
  globalSetup: "./e2e/support/global-setup.ts",
  globalTeardown: "./e2e/support/global-teardown.ts",
  // Specs use separate accounts, so they can run side by side; two workers keep a dev server responsive.
  workers: process.env.CI ? 1 : 2,
  retries: 0,
  timeout: 90_000,
  expect: { timeout: 15_000 },
  forbidOnly: Boolean(process.env.CI),
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : [["list"]],
  use: {
    baseURL,
    locale: "en-US",
    timezoneId: "Asia/Ho_Chi_Minh",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    {
      name: "desktop",
      testIgnore: /\.phone\.spec\.ts$/,
      use: { ...devices["Desktop Chrome"], ...browser, viewport: { width: 1280, height: 900 } },
    },
    {
      name: "phone",
      testMatch: /\.phone\.spec\.ts$/,
      // Chromium-based phone profile: Edge and Chromium only emulate Chromium devices.
      use: { ...devices["Pixel 7"], ...browser, viewport: { width: 390, height: 844 } },
    },
  ],
  // /login needs no API data, so the app counts as up while the home page (the catalog) still waits for its phase of the Go migration.
  // Another stack (E2E_BASE_URL, e.g. a dev server on :3000) is already running.
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : { command: "npm run build && npx next start -p 3100", env: { NEXT_DIST_DIR: ".next-e2e", ...storageCsp }, url: `${baseURL}/login`, reuseExistingServer: false, timeout: 300_000 },
});
