import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { inOnboarding } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal, logout, sidebar } from "../lib/ui";

async function addCategory(page: Page, name: string): Promise<void> {
  await page.getByRole("button", { name: en["menu.category.add"] }).click();
  await page.getByLabel(en["menu.category.name"]).fill(name);
  await page.getByRole("button", { name: en["menu.category.add_submit"], exact: true }).click();
  await expect(page.getByRole("heading", { level: 3, name })).toBeVisible();
}

async function startItem(page: Page, category: string, name: string): Promise<void> {
  await page
    .getByRole("region", { name: category })
    .getByRole("link", { name: en["menu.item.add"] })
    .click();
  await expect(page.getByRole("heading", { name: en["item.title_new"] })).toBeVisible();
  await page.getByLabel(en["item.name"], { exact: true }).fill(name);
}

// A Menuly Admin builds E2E Bistro's menu: two categories and two items (one with a Half and a
// Full price, veg, Jain-friendly, contains milk; one with its price on request), and puts the
// categories in order. The Owner then finds both items as drafts, edits a description, sets
// the tax display and hides a category (FR-4.1 to FR-4.11).
test("menu-entry", async ({ page }) => {
  // A new restaurant's menu: the team writes it without a recorded request (D-144).
  inOnboarding("e2e-bistro", []);
  await loginInternal(page, "admin@example.test");
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Bistro" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "E2E Bistro" })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await expect(page.getByText(en["menu.empty"])).toBeVisible();
  await expectAccessible(page);

  await addCategory(page, "Starters");
  await addCategory(page, "Mains");
  await expectAccessible(page);

  // An item with two labelled prices, a dietary class, Jain-friendly and an allergen.
  await startItem(page, "Starters", "Paneer Tikka");
  await page.getByLabel(en["item.description"]).fill("Paneer marinated in spiced yoghurt.");
  await page.getByLabel(en["item.dietary"]).selectOption("veg");
  await page.getByLabel(en["item.jain"]).check();
  await page.getByRole("radio", { name: en["allergen.state.contains"], exact: true }).check();
  await page.getByRole("checkbox", { name: en["allergen.milk"], exact: true }).check();
  await page.getByLabel("Label for price 1").selectOption("half");
  await page.getByLabel("Amount in rupees for price 1").fill("180");
  await page.getByRole("button", { name: en["prices.add"] }).click();
  await page.getByLabel("Label for price 2").selectOption("full");
  await page.getByLabel("Amount in rupees for price 2").fill("320");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.create"] }).click();
  await expect(page.getByRole("link", { name: "Paneer Tikka" })).toBeVisible();
  await expect(page.getByText("₹180 Half · ₹320 Full")).toBeVisible();

  // An item whose price is on request.
  await startItem(page, "Starters", "Chef's Special");
  await page.getByRole("radio", { name: en["prices.mode.on_request"] }).check();
  await expect(page.getByLabel("Amount in rupees for price 1")).toHaveCount(0);
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.create"] }).click();
  await expect(page.getByRole("link", { name: "Chef's Special" })).toBeVisible();
  // In the list: on a wide screen the preview beside it says it too.
  await expect(
    page
      .getByRole("listitem")
      .filter({ has: page.getByRole("link", { name: "Chef's Special" }) })
      .getByText(en["menu.item.price_on_request"]),
  ).toBeVisible();

  // The categories change places.
  await page.getByRole("button", { name: `Move Mains up`, exact: true }).click();
  await expect(page.getByRole("heading", { level: 3 }).first()).toHaveText("Mains");
  await expectAccessible(page);
  await logout(page);

  // The Owner sees both items as drafts and saves one, which approves it.
  await fillLogin(page, APP_ORIGIN, USERS.otherOwner);
  await expectHome(page, "restaurant", { restaurant: "E2E Bistro" });
  await expectAccessible(page);
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await expect(page.getByText(en["menu.item.draft"])).toHaveCount(2);
  await expectAccessible(page);

  await page.getByRole("link", { name: "Paneer Tikka" }).click();
  await expect(page.getByRole("heading", { name: en["item.title_edit"] })).toBeVisible();
  await expect(page.getByText(en["menu.item.draft"])).toBeVisible();
  await page
    .getByLabel(en["item.description"])
    .fill("Paneer marinated in spiced yoghurt and grilled in the tandoor.");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["save.not_live"])).toBeVisible();
  await page.getByRole("link", { name: en["item.back"] }).click();

  // Tax display: inclusive, for every price.
  await (await sidebar(page)).getByRole("link", { name: en["restaurant.nav.home"] }).click();
  await page.getByRole("link", { name: en["menu.link.settings"] }).click();
  await expect(page.getByRole("radio", { name: en["settings.tax.not_specified"] })).toBeChecked();
  await expectAccessible(page);
  await page.getByRole("radio", { name: en["settings.tax.inclusive"] }).check();
  await page.getByRole("button", { name: en["settings.tax.save"] }).click();
  await expect(page.getByText(en["settings.tax.saved"])).toBeVisible();
  await expectAccessible(page);

  // Hide the Starters category: the emergency path stays with the Owner (D-94, D-106).
  await (await sidebar(page)).getByRole("link", { name: en["menu.title"], exact: true }).click();
  await page.getByRole("button", { name: "Hide Starters" }).click();
  await expect(page.getByRole("button", { name: "Show Starters" })).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Starters" }).getByText(en["menu.category.hidden"]),
  ).toBeVisible();
  await expectAccessible(page);
});
