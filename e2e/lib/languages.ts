import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { hi } from "../../packages/i18n/src/hi";
import { kn } from "../../packages/i18n/src/kn";
import { ta } from "../../packages/i18n/src/ta";
import { expectAccessible } from "./a11y";
import { setUILocale } from "./db";
import { expect } from "./test";

export const STRINGS = { en, kn, hi, ta };
export type Locale = keyof typeof STRINGS;
export const LOCALES: Locale[] = ["en", "kn", "hi", "ta"];

// What is wider than the screen, named so that a failure says where to look.
const overflow = (page: Page) =>
  page.evaluate(() => {
    const root = document.documentElement;
    if (root.scrollWidth <= root.clientWidth) return [];
    return [...document.querySelectorAll("body *")]
      .filter((e) => e.getBoundingClientRect().right > root.clientWidth + 0.5)
      .map((e) => `${e.tagName.toLowerCase()}.${e.className}: ${e.textContent?.slice(0, 40)}`)
      .slice(0, 4);
  });

// The screen as it is now, in one language: it fits the width and axe passes.
// E2E_SCREENSHOTS names a folder for a picture of every screen in every language.
export async function fits(page: Page, locale: Locale, screen: string): Promise<void> {
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  await expect(page.getByRole("heading").first()).toBeVisible();
  await expect(page.getByText(STRINGS[locale]["common.loading"], { exact: true })).toHaveCount(0);
  const folder = process.env["E2E_SCREENSHOTS"];
  if (folder) {
    const width = page.viewportSize()?.width ?? 0;
    await page.screenshot({ path: `${folder}/${screen}-${locale}-${width}.png`, fullPage: true });
  }
  expect.soft(await overflow(page), `${screen} in ${locale} is wider than the screen`).toEqual([]);
  await expectAccessible(page);
}

// The same screen in each of the four languages, of the signed-in user `email`.
export async function inEveryLanguage(
  page: Page,
  email: string,
  screen: string,
  url: string,
  ready?: (strings: (typeof STRINGS)[Locale]) => Promise<void>,
): Promise<void> {
  for (const locale of LOCALES) {
    setUILocale(email, locale);
    await page.goto(url);
    await ready?.(STRINGS[locale]);
    await fits(page, locale, screen);
  }
}
