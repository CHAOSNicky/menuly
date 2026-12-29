import { defineConfig, devices } from "@playwright/test";

// Chromium, Firefox and WebKit, each at a desktop and a 360 px wide viewport.
// E2E_BROWSERS (comma separated) narrows the list, for a machine that has only
// some of the browsers installed.
const wanted = (process.env["E2E_BROWSERS"] ?? "chromium,firefox,webkit").split(",");
const engines = [
  { name: "chromium", device: devices["Desktop Chrome"] },
  { name: "firefox", device: devices["Desktop Firefox"] },
  { name: "webkit", device: devices["Desktop Safari"] },
].filter((engine) => wanted.includes(engine.name));

// Set only where the browsers cannot be installed (the cloud image); unset in CI.
const executablePath = process.env["PLAYWRIGHT_CHROMIUM_EXECUTABLE"];
// Without hinting, letters stand where the font puts them, not on whole pixels as the
// installed browser's default does: the locked pictures are the same on every machine.
const chromium = {
  launchOptions: {
    args: ["--font-render-hinting=none"],
    ...(executablePath ? { executablePath } : {}),
  },
};

const viewports = [
  { name: "desktop", viewport: { width: 1280, height: 800 } },
  { name: "mobile", viewport: { width: 360, height: 740 } },
];

export default defineConfig({
  testDir: "./journeys",
  globalSetup: "./global-setup.ts",
  // The development page of the menu designs (menu-designs.spec.ts); it is in no build.
  webServer: {
    command: "pnpm --filter @menuly/public-menu exec vite --port 5199 --strictPort",
    url: "http://127.0.0.1:5199/designs.html",
    cwd: "..",
    reuseExistingServer: false,
  },
  // The journeys share one database and reset it before each journey.
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env["CI"],
  retries: 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: process.env["CI"]
    ? [["list"], ["html", { open: "never", outputFolder: "playwright-report" }]]
    : [["list"]],
  use: {
    ignoreHTTPSErrors: true,
    trace: "off",
    screenshot: "off",
    video: "off",
  },
  projects: engines.flatMap((engine) =>
    viewports.map((size) => ({
      name: `${engine.name}-${size.name}`,
      use: {
        ...engine.device,
        ...(engine.name === "chromium" ? chromium : {}),
        viewport: size.viewport,
      },
    })),
  ),
});
