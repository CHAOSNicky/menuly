import type { Locator, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { kn } from "../../packages/i18n/src/kn";
import { expectAccessible } from "../lib/a11y";
import { addApprovedItems, approveEnglish, restaurantApproves, setUILocale } from "../lib/db";
import { ADMIN_ORIGIN, APP_ORIGIN, SEED_PASSWORD, USERS } from "../lib/env";
import { clearMail, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal } from "../lib/ui";

const ADMIN = "admin@example.test";
const OWNER_HOST = new URL(APP_ORIGIN).hostname;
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
  await page
    .getByRole("navigation", { name: en["shell.nav.label"] })
    .getByRole("link", { name: en["languages.title"] })
    .click();
}

// The sheet row, or the review entry, of one subject by its English.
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

async function checkAndSend(page: Page, count: number, title: string): Promise<void> {
  await page
    .getByRole("button", { name: fill(en["translation.check_all"], { n: String(count) }) })
    .click();
  await page
    .getByRole("button", { name: fill(en["translation.send"], { n: String(count) }) })
    .click();
  const dialog = page.getByRole("dialog", { name: en["translation.send.title"] });
  await dialog.getByLabel(en["reviews.builder.title_field"]).fill(title);
  await dialog.getByLabel(en["admin.field.assignee"]).selectOption({ label: "Menuly Admin" });
  await expectAccessible(page);
  await dialog.getByRole("button", { name: en["translation.send.submit"], exact: true }).click();
  await expect(page.getByRole("link", { name: en["translation.send.open"] })).toBeVisible();
  await expectAccessible(page);
}

async function reviewLink(): Promise<string> {
  const mail = await waitForMail(USERS.owner);
  const link = /https:\/\/[^\s"<>]+\/r\/[^\s"<>]+\/reviews\/[^\s"<>]+/.exec(mail.text)?.[0];
  expect(link, "the review link in the email").toBeTruthy();
  return link ?? "";
}

async function approveEntry(page: Page, name: string): Promise<void> {
  await page.getByRole("button", { name: fill(en["review.approve_item"], { name }) }).click();
  await expect(rowOf(page, name).getByText(en["review.decision.approved"])).toBeVisible();
}

async function sendBack(page: Page, name: string, comment: string): Promise<void> {
  await page.getByRole("button", { name: fill(en["review.request_item"], { name }) }).click();
  await page.getByLabel(fill(en["review.comment_label"], { name })).fill(comment);
  await page.getByRole("button", { name: en["actions.confirm"] }).click();
  await expect(rowOf(page, name).getByText(en["review.decision.changes_requested"])).toBeVisible();
}

// The Owner selects Kannada; a Menuly Admin translates, checks and sends; the Owner approves
// part by the emailed link and comments on the rest; the corrected text is approved (D-113).
test("restaurant approves Kannada", async ({ page }) => {
  test.setTimeout(120_000);
  approveEnglish(SEEDED);

  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await openOwnerLanguages(page);
  const who = fill(en["languages.who_approves"], { language: "Kannada" });
  await page.getByLabel(who).selectOption("restaurant");
  await expect(page.getByRole("status")).toHaveText(en["languages.saved"]);
  await expectAccessible(page);

  await loginInternal(page, ADMIN);
  await openSheet(page, "Kannada");
  await expectAccessible(page);
  await translate(page, "Kannada", "Breakfast", "ಉಪಾಹಾರ");
  await translate(page, "Kannada", "Masala Dosa", "ಮಸಾಲೆ ದೋಸೆ");
  await translate(page, "Kannada", "Beverages", "ಪಾನೀಯಗಳು");
  await translate(page, "Kannada", "Filter Coffee", "ಫಿಲ್ಟರ್ ಕಾಫಿ");
  await expectAccessible(page);
  await checkAndSend(page, 4, "Kannada menu");

  // The Owner has not signed in since the email: the link leads through the login.
  const link = await reviewLink();
  await page.context().clearCookies({ domain: OWNER_HOST });
  await page.goto(link);
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
  await page.getByLabel(en["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(en["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
  await expect(page).toHaveURL(link);
  await expect(rowOf(page, "Masala Dosa").getByText("ಮಸಾಲೆ ದೋಸೆ")).toBeVisible();
  await expectAccessible(page);
  await approveEntry(page, "Masala Dosa");
  await approveEntry(page, "Filter Coffee");
  await sendBack(page, "Breakfast", "Use the usual word.");
  await sendBack(page, "Beverages", "Use the singular.");
  await expectAccessible(page);

  await clearMail();
  await openSheet(page, "Kannada");
  await expect(rowOf(page, "Breakfast").getByText("Use the usual word.")).toBeVisible();
  await translate(page, "Kannada", "Breakfast", "ತಿಂಡಿ");
  await translate(page, "Kannada", "Beverages", "ಪಾನೀಯ");
  await checkAndSend(page, 2, "Kannada corrections");

  const second = await reviewLink();
  await page.context().clearCookies({ domain: OWNER_HOST });
  await page.goto(second);
  await page.getByLabel(en["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(en["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
  await page.getByRole("button", { name: fill(en["review.approve_all"], { n: "2" }) }).click();
  await expect(page.getByRole("status").filter({ hasText: en["review.done.all"] })).toBeVisible();
  await expectAccessible(page);

  await page.goto(`${APP_ORIGIN}/`);
  await openOwnerLanguages(page);
  await expect(
    page.getByText(fill(en["languages.count.approved"], { n: "4", total: "4" })),
  ).toBeVisible();
});

// A language nobody selected is Menuly's: the translator approves it (D-112).
test("Menuly approves Hindi", async ({ page }) => {
  approveEnglish(SEEDED);
  await loginInternal(page, ADMIN);
  await openSheet(page, "Hindi");
  await translate(page, "Hindi", "Masala Dosa", "मसाला डोसा");
  await translate(page, "Hindi", "Beverages", "पेय");
  await page.getByRole("button", { name: fill(en["translation.approve_all"], { n: "2" }) }).click();
  await expect(
    rowOf(page, "Beverages").getByText(en["translation.state.approved"], { exact: true }),
  ).toBeVisible();
  await expectAccessible(page);

  await adminLanguages(page);
  await expect(
    page.getByText(fill(en["languages.count.approved"], { n: "2", total: "4" })),
  ).toBeVisible();
  await expectAccessible(page);
});

// New English outdates the approved translation and sets the waiting one aside (D-111).
test("English change marks outdated", async ({ page }) => {
  test.setTimeout(120_000);
  approveEnglish(SEEDED);
  restaurantApproves("e2e-cafe", "kn");

  await loginInternal(page, ADMIN);
  await openSheet(page, "Hindi");
  await translate(page, "Hindi", "Masala Dosa", "मसाला डोसा");
  await rowOf(page, "Masala Dosa")
    .getByRole("button", { name: en["translation.approve"], exact: true })
    .click();
  await expect(
    rowOf(page, "Masala Dosa").getByText(en["translation.state.approved"], { exact: true }),
  ).toBeVisible();
  await openSheet(page, "Kannada");
  await translate(page, "Kannada", "Masala Dosa", "ಮಸಾಲೆ ದೋಸೆ");
  await checkAndSend(page, 1, "Kannada dosa");
  const link = await reviewLink();

  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await page.getByRole("link", { name: "Masala Dosa", exact: true }).click();
  await page.getByLabel(en["item.name"], { exact: true }).fill("Mysore Masala Dosa");
  await page.getByRole("button", { name: en["item.save_approve"] }).click();
  await expect(page.getByText(en["item.approved"])).toBeVisible();

  await page.goto(link);
  await expect(page.getByText(en["review.decision.source_changed"])).toBeVisible();
  await expect(page.getByRole("button", { name: /^Approve/ })).toHaveCount(0);
  await expectAccessible(page);

  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await openSheet(page, "Hindi");
  const row = rowOf(page, "Mysore Masala Dosa");
  await expect(row.getByText(en["translation.state.outdated"], { exact: true })).toBeVisible();
  await expectAccessible(page);
  await row.getByRole("button", { name: en["translation.still_correct"] }).click();
  await expect(row.getByText(en["translation.state.approved"], { exact: true })).toBeVisible();
});

// A Platform Owner corrects a fixed public word and approves the words of a language (D-114).
test("fixed words", async ({ page }) => {
  await loginInternal(page, USERS.platformOwner);
  await page.getByRole("link", { name: en["vocabulary.title"] }).click();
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
  await page.getByRole("link", { name: kn["vocabulary.title"] }).click();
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
  await expect(page.getByRole("combobox").first()).toBeVisible();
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
