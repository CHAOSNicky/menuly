// The two menu designs on the development page: accessible and usable on a small phone in
// four languages, and looking as locked. It needs no account and no data.
import { spawn } from "node:child_process";
import type { ChildProcess } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const PORT = 5199;
const PAGE = `http://127.0.0.1:${PORT}/designs.html`;
const LOCALES = ["en", "kn", "hi", "ta"];
const DESIGNS = ["ember"];

let server: ChildProcess | undefined;

test.beforeAll(async () => {
  server = spawn(
    "pnpm",
    ["--filter", "@menuly/public-menu", "exec", "vite", "--port", String(PORT), "--strictPort"],
    { cwd: root, stdio: "ignore", detached: true },
  );
  await expect
    .poll(
      () =>
        fetch(PAGE).then(
          (r) => r.ok,
          () => false,
        ),
      { timeout: 60_000 },
    )
    .toBe(true);
});

test.afterAll(() => {
  // The group: pnpm and the server it started.
  if (server?.pid) process.kill(-server.pid, "SIGTERM");
});

async function open(page: Page, design: string, locale: string, extra = "") {
  await page.goto(`${PAGE}?design=${design}&lang=${locale}${extra}`);
  await expect(page.locator(`.mr-${design} h1`).first()).toBeVisible();
  await ready(page);
}

// Every picture and font is in before anything is measured.
async function ready(page: Page) {
  await page.evaluate(async () => {
    const images = [...document.images];
    for (const image of images) image.loading = "eager";
    await Promise.all(images.map((image) => image.decode().catch(() => {})));
    await document.fonts.ready;
  });
}

async function expectUsable(page: Page) {
  const result = await new AxeBuilder({ page }).analyze();
  expect(
    result.violations
      .filter((v) => v.impact === "serious" || v.impact === "critical")
      .map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(" | ")}`),
  ).toEqual([]);
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    "sideways scroll",
  ).toBeLessThanOrEqual(0);
  const small: string[] = [];
  for (const control of await page.locator("button:visible, input:visible").all()) {
    const box = await control.boundingBox();
    if (box && (box.width < 44 || box.height < 44)) {
      small.push(`${await control.innerText()} ${box.width}×${box.height}`);
    }
  }
  expect(small, "touch targets under 44 px").toEqual([]);
}

// The dish's name, price and picture, where they are drawn over one another.
const covered = (page: Page) =>
  page.evaluate(() => {
    const boxes = (parent: Element, selector: string) =>
      [...parent.querySelectorAll(selector)].map((e) => e.getBoundingClientRect());
    const over = (a: DOMRect, b: DOMRect) =>
      a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1;
    return [...document.querySelectorAll(".mr-card, .mr-rail-card, .mr-ticket, .mr-hero")].flatMap(
      (card) =>
        boxes(card, "h3, h4, .mr-hero-name").flatMap((name) =>
          boxes(card, ".mr-price, .mr-thumb, .mr-tag")
            .filter((other) => over(name, other))
            .map(() => card.className),
        ),
    );
  });

for (const design of DESIGNS) {
  test.describe(`${design} design`, () => {
    // Each test sets its own phone size, so the desktop projects would only repeat them.
    test.skip(({ viewport }) => (viewport?.width ?? 0) > 500, "run once per browser");

    for (const locale of LOCALES) {
      for (const width of [390, 360]) {
        test(`is usable at ${width} px in ${locale}`, async ({ page }) => {
          await page.setViewportSize({ width, height: 844 });
          await open(page, design, locale, "&effects=0");
          await expectUsable(page);
          // Opened from far down the list, the dish page still starts at its top.
          await page.locator(".mr-card .mr-open").first().click();
          await expect(page.locator(".mr-detail-arch")).toBeInViewport({ ratio: 0.99 });
          await ready(page);
          await expectUsable(page);
        });
      }

      test(`long names cover nothing in ${locale}`, async ({ page }) => {
        await page.setViewportSize({ width: 360, height: 844 });
        await open(page, design, locale, "&effects=0&long=1");
        await expectUsable(page);
        expect(await covered(page)).toEqual([]);
      });

      test(`looks as locked in ${locale}`, async ({ page }, info) => {
        test.skip(info.project.name !== "chromium-mobile", "pictures are locked in Chromium");
        await page.setViewportSize({ width: 390, height: 844 });
        const options = { maxDiffPixelRatio: 0.01, animations: "disabled" as const };
        await open(page, design, locale, "&effects=0");
        await expect(page).toHaveScreenshot(`${design}-top-${locale}.png`, options);
        await page.locator(".mr-category").nth(1).click();
        await ready(page);
        await expect(page.locator(".mr-dishes")).toHaveScreenshot(
          `${design}-category-${locale}.png`,
          options,
        );
        await page.locator(".mr-card .mr-open").first().click();
        await ready(page);
        await expect(page).toHaveScreenshot(`${design}-dish-${locale}.png`, options);
      });
    }
  });
}
