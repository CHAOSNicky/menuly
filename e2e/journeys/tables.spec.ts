import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { taxIncluded } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { inEveryLanguage } from "../lib/languages";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, sidebar } from "../lib/ui";

const text = (key: keyof typeof en, params: Record<string, string> = {}) =>
  Object.entries(params).reduce<string>((s, [k, v]) => s.replace(`{${k}}`, v), en[key]);

// The Owner adds tables, downloads a QR code, switches ordering on and gives a Staff
// member Counter access (D-121, D-122, D-176).
test("tables: set up, download a QR code and switch ordering on", async ({ page, browser }) => {
  taxIncluded("e2e-cafe");
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  const home = page.url();
  await (await sidebar(page)).getByRole("link", { name: en["tables.title"] }).click();
  await expect(page.getByText(en["tables.empty"])).toBeVisible();
  await page.getByLabel(en["tables.from"]).fill("1");
  await page.getByLabel(en["tables.to"]).fill("3");
  await page.getByRole("button", { name: en["tables.add"] }).click();
  // A grid of the tables; the chosen one's QR and actions are below it.
  await page.getByRole("button", { name: "Table 3", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Table 3" })).toBeVisible();
  await expect(
    page.getByRole("img", { name: text("tables.qr_alt", { table: "Table 3" }) }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Table 1", exact: true }).click();

  // The link a QR code holds opens the table's page on the restaurant's host.
  const link = await page.getByText(/\/q\//).first().textContent();
  const context = await browser.newContext();
  const phone = await context.newPage();
  await phone.goto(link ?? "");
  await expect(phone.getByRole("heading", { name: "E2E Cafe" })).toBeVisible();
  await expect(phone.getByText("Test page")).toBeVisible();
  await expect(phone.getByText("Table 1")).toBeVisible();
  await expectAccessible(phone);
  await context.close();

  const downloading = page.waitForEvent("download");
  await page.getByRole("link", { name: text("tables.download_png", { table: "Table 1" }) }).click();
  expect((await downloading).suggestedFilename()).toMatch(/\.png$/);

  await page.getByRole("checkbox", { name: en["tables.ordering_on"] }).check();
  await page.getByRole("button", { name: en["tables.save_ordering"] }).click();
  await expect(page.getByText(en["tables.saved"])).toBeVisible();
  await expectAccessible(page);

  // A change that is not saved says so, and outlasts the other Save button.
  const toKitchen = page.getByRole("radio", { name: en["tables.route.kitchen"] });
  await toKitchen.check();
  await expect(page.getByText(en["tables.not_saved"])).toBeVisible();
  await page.getByRole("radio", { name: en["tables.rule.managers"] }).check();
  await page.getByRole("button", { name: en["tables.save_rule"] }).click();
  await expect(page.getByText(en["tables.saved"])).toBeVisible();
  await expect(toKitchen).toBeChecked();
  await expect(page.getByText(en["tables.not_saved"])).toBeVisible();
  await expectAccessible(page);

  await page.goto(`${home}/members`);
  const counter = page.getByRole("checkbox", {
    name: text("members.counter_access_for", { name: "Test Staff" }),
  });
  await counter.check();
  await expect(counter).toBeChecked();
  await expectAccessible(page);

  await inEveryLanguage(page, USERS.owner, "tables", `${home}/tables`, async (strings) => {
    // With a change not yet saved, so that its note is seen to fit too.
    await page.getByRole("radio", { name: strings["tables.route.kitchen"] }).check();
    await expect(page.getByText(strings["tables.not_saved"])).toBeVisible();
  });
  await inEveryLanguage(page, USERS.owner, "members", `${home}/members`);
});
