// The two menu designs on the development page: accessible and usable on a small phone in
// four languages, and looking as locked. It needs no account and no data.
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

// Served by the development server that playwright.config.ts starts.
const PAGE = "http://127.0.0.1:5199/designs.html";
const LOCALES = ["en", "kn", "hi", "ta"];
const DESIGNS = ["ember", "blossom"];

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
  // A font the browser refuses only changes the look a little, so a picture may not show it.
  const refused = await page.evaluate(() =>
    [...document.fonts].filter((font) => font.status === "error").map((font) => font.family),
  );
  expect(refused, "fonts the browser refuses").toEqual([]);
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
    // To a hundredth of a pixel: Firefox measures a 44 px button as 43.99999.
    const px = (length: number) => Math.round(length * 100) / 100;
    if (box && (px(box.width) < 44 || px(box.height) < 44)) {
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
    const cards = ".mr-card, .mr-rail-card, .mr-ticket, .mr-hero, .mr-offer, .mr-house";
    return [...document.querySelectorAll(cards)].flatMap((card) =>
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

    test("moves its slides by the arrows and the dots", async ({ page }) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await open(page, design, "en");
      const track = page.locator(".mr-track");
      const dots = page.locator(".mr-dot");
      const on = async (slide: number) => {
        await expect
          .poll(() => track.evaluate((e) => Math.round((e.scrollLeft / e.clientWidth) * 100)))
          .toBe(slide * 100);
        await expect(dots.nth(slide)).toHaveAttribute("aria-current", "true");
      };
      await on(0);
      await page.getByRole("button", { name: "Next" }).first().click();
      await on(1);
      await dots.nth(0).click();
      await on(0);
    });

    for (const locale of LOCALES) {
      for (const width of [390, 360]) {
        test(`is usable at ${width} px in ${locale}`, async ({ page }) => {
          await page.setViewportSize({ width, height: 844 });
          await open(page, design, locale, "&effects=0");
          await expectUsable(page);
          // Opened from far down the list, the dish page still starts at its top.
          await page.locator(".mr-card .mr-open").first().click();
          await expect(page.locator(".mr-detail-arch")).toBeInViewport({ ratio: 0.99 });
          // Spice 2 of 5: the lit and unlit marks must look different.
          const marks = await page
            .locator(".mr-detail .mr-spice > span:not(.mr-sr)")
            .evaluateAll((list) =>
              list.map((e) => {
                const style = getComputedStyle(e);
                return `${style.backgroundImage} ${style.backgroundColor} ${style.opacity}`;
              }),
            );
          expect(marks).toHaveLength(5);
          expect(marks[4]).not.toBe(marks[0]);
          await ready(page);
          await expectUsable(page);
        });
      }

      test(`long names cover nothing in ${locale}`, async ({ page }) => {
        await page.setViewportSize({ width: 360, height: 844 });
        await open(page, design, locale, "&effects=0&long=1");
        await expectUsable(page);
        expect(await covered(page)).toEqual([]);
        // The restaurant's own name wraps and is never cut off. Letters may stand above a
        // line box; they are cut where they run past their slide or the menu.
        const cut = await page.locator("h1:visible, .mr-slab:visible").evaluateAll((list) =>
          list
            .filter((e) => {
              const frame = (
                e.closest(".mr-slide") ??
                e.closest(".mr-menu") ??
                e
              ).getBoundingClientRect();
              const box = e.getBoundingClientRect();
              return (
                e.scrollWidth > e.clientWidth + 1 ||
                box.left < frame.left - 1 ||
                box.right > frame.right + 1
              );
            })
            .map((e) => e.textContent),
        );
        expect(cut).toEqual([]);
      });

      test(`looks as locked in ${locale}`, async ({ page }, info) => {
        test.skip(info.project.name !== "chromium-mobile", "pictures are locked in Chromium");
        await page.setViewportSize({ width: 390, height: 844 });
        // Soft: one run shows every picture that differs, and the test still fails.
        const options = { maxDiffPixelRatio: 0.01, animations: "disabled" as const };
        await open(page, design, locale, "&effects=0");
        await expect.soft(page).toHaveScreenshot(`${design}-top-${locale}.png`, options);
        await page.locator(".mr-category").nth(1).click();
        await ready(page);
        await expect
          .soft(page.locator(".mr-dishes"))
          .toHaveScreenshot(`${design}-category-${locale}.png`, options);
        await page.locator(".mr-card .mr-open").first().click();
        await ready(page);
        await expect.soft(page).toHaveScreenshot(`${design}-dish-${locale}.png`, options);
      });
    }
  });
}
