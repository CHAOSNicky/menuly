import type { Locator, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { inOnboarding, menuLanguages } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { waitForMail } from "../lib/mail";
import { drawnJpeg, jpegFile } from "../lib/pictures";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal, sendMenu, sidebar } from "../lib/ui";

const preview = (page: Page) =>
  page.getByRole("region", { name: en["branding.preview.title"], exact: true });
const slogan = (page: Page) => page.getByLabel(en["branding.slogan"]);
const saveButton = (page: Page) =>
  page.getByRole("button", { name: en["branding.save"], exact: true });

// Each picture of this part of the page has arrived.
const loaded = (part: Locator) =>
  expect
    .poll(() =>
      part.locator("img").evaluateAll((list) =>
        list.map((img) => {
          const image = img as HTMLImageElement;
          image.loading = "eager";
          return image.complete && image.naturalWidth > 0;
        }),
      ),
    )
    .not.toContain(false);

const noSidewaysScroll = async (page: Page) =>
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    "sideways scroll",
  ).toBeLessThanOrEqual(0);

// The Owner sets the look and sees the menu in it before and after saving (FR-9.6).
test("owner brands the menu and previews it", async ({ page }) => {
  menuLanguages("e2e-cafe", ["kn"]);
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await (
    await sidebar(page)
  )
    .getByRole("link", { name: en["branding.title"], exact: true })
    .click();
  await expect(page.getByRole("heading", { level: 2, name: en["branding.title"] })).toBeVisible();

  await page.getByRole("radio", { name: /Blossom/ }).check();
  await page.getByLabel(en["branding.main_colour"], { exact: true }).fill("#7a1f2b");
  await page.getByLabel(en["branding.accent_colour"], { exact: true }).fill("#d97f9b");
  await slogan(page).fill("Hot from the kitchen");
  await page
    .getByLabel(en["branding.logo"], { exact: true })
    .setInputFiles(jpegFile("logo.jpg", await drawnJpeg(page, "E2E", { width: 400, height: 400 })));
  await expect(page.getByText(en["upload.ready"])).toBeVisible();
  // Before anything is saved.
  await expect(preview(page).getByText("Hot from the kitchen")).toBeVisible();
  await expect(preview(page).locator(".mr-blossom")).toBeVisible();
  await loaded(preview(page).locator(".mr-logo"));
  await page.getByRole("checkbox", { name: en["branding.confirm"] }).check();
  await noSidewaysScroll(page);
  await expectAccessible(page);
  await saveButton(page).click();
  await expect(page.getByText(en["branding.saved"])).toBeVisible();

  await page.reload();
  await expect(slogan(page)).toHaveValue("Hot from the kitchen");
  await expect(page.getByRole("radio", { name: /Blossom/ })).toBeChecked();
  await expect(page.getByRole("img", { name: en["branding.logo.current"] })).toBeVisible();
  await loaded(preview(page).locator(".mr-logo"));

  // The saved menu on its own page, in Kannada, and filling the screen.
  await (
    await sidebar(page)
  )
    .getByRole("link", { name: en["branding.nav_preview"], exact: true })
    .click();
  await expect(preview(page).getByText("Hot from the kitchen")).toBeVisible();
  await preview(page).getByRole("button", { name: "ಕನ್ನಡ" }).click();
  await expect(preview(page).locator(".mr-menu")).toHaveAttribute("lang", "kn");
  await noSidewaysScroll(page);
  await expectAccessible(page);
  await preview(page).getByRole("button", { name: en["branding.preview.full"] }).click();
  await expectAccessible(page);
  await preview(page).getByRole("button", { name: en["branding.preview.close"] }).click();
});

// During onboarding the team prepares the look and the restaurant approves it (D-143).
test("team prepares branding and the owner approves it", async ({ page }) => {
  test.setTimeout(120_000);
  inOnboarding("e2e-cafe", []);
  await loginInternal(page, "admin@example.test");
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await page.getByRole("link", { name: en["branding.title"], exact: true }).click();
  await slogan(page).fill("Made fresh every morning");
  await expect(preview(page).getByText("Made fresh every morning")).toBeVisible();
  await noSidewaysScroll(page);
  await expectAccessible(page);
  await saveButton(page).click();
  await expect(page.getByText(en["branding.saved_waiting"])).toBeVisible();
  await sendMenu(page);

  const mail = await waitForMail(USERS.owner);
  const link = /https:\/\/[^\s"<>]+\/r\/[0-9a-f-]+\/menu\/approve/.exec(mail.text)?.[0] ?? "";
  await page.goto(link);
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await page.goto(link);
  await expect(page.getByText("Made fresh every morning")).toBeVisible();
  for (const name of ["Masala Dosa", "Filter Coffee"]) {
    await page.getByLabel(en["menu_approval.tick"].replace("{name}", name)).check();
  }
  await expectAccessible(page);
  await page.getByRole("button", { name: en["menu_approval.approve"] }).click();
  await expect(page.getByText(en["menu_approval.approved"])).toBeVisible();

  await (
    await sidebar(page)
  )
    .getByRole("link", { name: en["branding.nav_preview"], exact: true })
    .click();
  await expect(preview(page).getByText("Made fresh every morning")).toBeVisible();
});
