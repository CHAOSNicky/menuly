import type { Locator, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { kn } from "../../packages/i18n/src/kn";
import { expectAccessible } from "../lib/a11y";
import { addApprovedItems, approveEnglish, inOnboarding, setUILocale } from "../lib/db";
import { ADMIN_ORIGIN, APP_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal, sendMenu, sidebar } from "../lib/ui";

const ADMIN = "admin@example.test";
const SEEDED = ["Masala Dosa", "Filter Coffee"];
type Language = "Kannada" | "Hindi" | "Tamil";

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

// The Languages page of E2E Cafe in the admin dashboard.
async function adminLanguages(page: Page): Promise<void> {
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "E2E Cafe" })).toBeVisible();
  await page.getByRole("link", { name: en["languages.title"] }).click();
  await expect(page.getByRole("heading", { level: 1, name: en["languages.title"] })).toBeVisible();
}

async function openSheet(page: Page, language: Language): Promise<void> {
  await adminLanguages(page);
  await page.getByRole("link", { name: fill(en["languages.open"], { language }) }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["translation.title"] }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { level: 2 }).first()).toBeVisible();
}

// The restaurant's Languages page, through the main navigation.
async function openOwnerLanguages(page: Page): Promise<void> {
  await (await sidebar(page)).getByRole("link", { name: en["languages.title"] }).click();
}

// The sheet row of one subject by its English.
const rowOf = (page: Page, english: string): Locator =>
  page
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { level: 2, name: english, exact: true }) });

async function translate(
  page: Page,
  language: Language,
  english: string,
  text: string,
): Promise<void> {
  const row = rowOf(page, english);
  await row
    .getByRole("textbox", { name: fill(en["translation.field.name"], { language }) })
    .fill(text);
  await row.getByRole("button", { name: en["translation.save"], exact: true }).click();
  await expect(row.getByText(en["translation.state.draft"], { exact: true })).toBeVisible();
}

async function checkAll(page: Page, names: string[]): Promise<void> {
  await page
    .getByRole("button", { name: fill(en["translation.check_all"], { n: String(names.length) }) })
    .click();
  for (const name of names) {
    await expect(
      rowOf(page, name).getByText(en["translation.state.checked"], { exact: true }),
    ).toBeVisible();
  }
}

// During onboarding the team translates the menu's draft English into the picked languages
// and checks it; the Owner approves English and translations together (D-161).
test("the team translates and the Owner approves once", async ({ page }) => {
  test.setTimeout(120_000);
  inOnboarding("e2e-cafe", ["kn"]);

  await loginInternal(page, ADMIN);
  await openSheet(page, "Kannada");
  await expectAccessible(page);
  await translate(page, "Kannada", "Breakfast", "ಉಪಾಹಾರ");
  await translate(page, "Kannada", "Masala Dosa", "ಮಸಾಲೆ ದೋಸೆ");
  await translate(page, "Kannada", "Beverages", "ಪಾನೀಯಗಳು");
  await translate(page, "Kannada", "Filter Coffee", "ಫಿಲ್ಟರ್ ಕಾಫಿ");
  await translate(page, "Kannada", "Chef's Special", "ಇಂದಿನ ವಿಶೇಷ");
  await expectAccessible(page);
  await checkAll(page, [
    "Breakfast",
    "Masala Dosa",
    "Chef's Special",
    "Beverages",
    "Filter Coffee",
  ]);
  await expectAccessible(page);

  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await openOwnerLanguages(page);
  // The Owner's counts are of approved English (D-111): the two categories until the three
  // dishes are approved.
  const approved = (n: string, total: string) =>
    page.getByText(fill(en["languages.count.approved"], { n, total })).first();
  await expect(approved("0", "2")).toBeVisible();
  await expectAccessible(page);

  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await sendMenu(page);

  await page.goto(`${APP_ORIGIN}/`);
  await page.getByRole("link", { name: en["dietary.approval_waiting"] }).click();
  await expect(page.getByText("ಮಸಾಲೆ ದೋಸೆ")).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["menu_approval.approve"] }).click();
  await expect(page.getByText(en["menu_approval.approved"])).toBeVisible();
  await openOwnerLanguages(page);
  await expect(approved("5", "5")).toBeVisible();
});

// New English from the Owner leaves a checked translation waiting for a new save (D-111).
test("new English asks for the translation again", async ({ page }) => {
  test.setTimeout(120_000);
  inOnboarding("e2e-cafe", ["hi"]);

  await loginInternal(page, ADMIN);
  await openSheet(page, "Hindi");
  await translate(page, "Hindi", "Masala Dosa", "मसाला डोसा");
  await checkAll(page, ["Masala Dosa"]);

  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await page.getByRole("link", { name: "Masala Dosa", exact: true }).click();
  await page.getByLabel(en["item.name"], { exact: true }).fill("Mysore Masala Dosa");
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["save.not_live"])).toBeVisible();

  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await openSheet(page, "Hindi");
  const row = rowOf(page, "Mysore Masala Dosa");
  await expect(row.getByText(en["translation.english_changed"])).toBeVisible();
  await expectAccessible(page);
  await translate(page, "Hindi", "Mysore Masala Dosa", "मैसूर मसाला डोसा");
  await checkAll(page, ["Mysore Masala Dosa"]);
});

// A Platform Owner corrects a fixed public word and approves the words of a language (D-114).
test("fixed words", async ({ page }) => {
  await loginInternal(page, USERS.platformOwner);
  await (await sidebar(page)).getByRole("link", { name: en["vocabulary.title"] }).click();
  await expect(page.getByRole("heading", { level: 1, name: en["vocabulary.title"] })).toBeVisible();
  await page.getByRole("button", { name: en["language.name.ta"], exact: true }).click();
  const word = page.getByRole("textbox", { name: "Veg", exact: true });
  await word.fill("சைவ உணவு");
  await expectAccessible(page);
  await page.getByRole("button", { name: /^Approve all/ }).click();
  await expect(
    page.getByRole("status").filter({ hasText: en["vocabulary.approved"] }),
  ).toBeVisible();
  await expect(page.getByText(en["vocabulary.not_approved"])).toHaveCount(0);
  await expect(word).toHaveValue("சைவ உணவு");
  await expectAccessible(page);
});

// The new screens with Kannada as the dashboard language and a menu of 100 more items: no
// accessibility violation and nothing wider than the screen (QR-5).
test("translation screens in Kannada with a long menu", async ({ page }) => {
  test.setTimeout(120_000);
  approveEnglish(SEEDED);
  addApprovedItems(100);

  const fits = async () =>
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      ),
      `sideways scroll on ${page.url()}`,
    ).toBeLessThanOrEqual(0);

  // Signed in with English, then the account's language is changed: the login helper reads
  // English.
  const inKannada = async (email: string) => {
    await loginInternal(page, email);
    setUILocale(email, "kn");
    await page.reload();
  };
  await inKannada(USERS.platformOwner);
  await (await sidebar(page, "kn")).getByRole("link", { name: kn["vocabulary.title"] }).click();
  await expect(page.getByRole("textbox", { name: "Veg", exact: true })).toBeVisible();
  await expectAccessible(page);
  await fits();

  // A second sign-in from the English login screen: no session, no remembered language.
  await page.context().clearCookies();
  await page.evaluate(() => localStorage.clear());
  await inKannada(ADMIN);
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await page.getByLabel(kn["admin.field.assignee"]).selectOption("all");
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await page.getByRole("link", { name: kn["languages.title"] }).click();
  await expect(page.getByRole("heading", { level: 1, name: kn["languages.title"] })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2 }).first()).toBeVisible();
  await expectAccessible(page);
  await fits();
  await page
    .getByRole("link", { name: /ಕನ್ನಡ|Kannada/ })
    .first()
    .click();
  await expect(page.getByRole("heading", { level: 2, name: "Dish 100" })).toBeVisible();
  await expectAccessible(page);
  await fits();
});
