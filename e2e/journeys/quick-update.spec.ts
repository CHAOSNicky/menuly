import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

// Staff of E2E Cafe change what Staff may change, from their phone (FR-4.11): Masala Dosa goes
// unavailable and is hidden while it is, Filter Coffee costs ₹35. The screen offers no menu
// editor and no visibility control, and what was saved is still there after a reload.
test("quick-update", async ({ page }) => {
  await fillLogin(page, APP_ORIGIN, USERS.staff);
  await expectHome(page, "restaurant");
  await expect(page.getByRole("link", { name: en["menu.link.edit"] })).toHaveCount(0);
  await expectAccessible(page);
  await page.getByRole("link", { name: en["menu.link.quick"] }).click();
  await expect(page.getByRole("heading", { level: 2, name: en["quick.title"] })).toBeVisible();
  await expect(page.getByRole("region", { name: "Breakfast" })).toBeVisible();
  await expectAccessible(page);

  // Availability saves at once, and the display rule appears while the item is unavailable.
  const dosa = page.getByRole("switch", { name: "Available: Masala Dosa" });
  await expect(dosa).toBeChecked();
  await expect(page.getByLabel("When unavailable: Masala Dosa")).toHaveCount(0);
  // The switch shows what the server holds, so it flips when the save is done.
  await dosa.click();
  await expect(page.getByText(en["quick.saved"])).toBeVisible();
  await expect(dosa).not.toBeChecked();
  const rule = page.getByLabel("When unavailable: Masala Dosa");
  await expect(rule).toBeVisible();
  await rule.selectOption("hide");
  await expect(rule).toHaveValue("hide");
  await expectAccessible(page);

  // Filter Coffee: ₹30 becomes ₹35 in the price editor.
  await page.getByRole("button", { name: "Edit prices: Filter Coffee" }).click();
  const amount = page.getByLabel("Amount in rupees for price 1");
  await expect(amount).toHaveValue("30");
  await amount.fill("35");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["prices.save"] }).click();
  await expect(page.getByText(en["prices.saved"])).toBeVisible();

  // No menu editor, no visibility control, no structure control.
  await expect(page.getByRole("button", { name: /^Hide / })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Show / })).toHaveCount(0);
  await expect(page.getByRole("link", { name: en["menu.item.add"] })).toHaveCount(0);
  await expect(
    page
      .getByRole("navigation", { name: en["shell.nav.label"] })
      .getByRole("link", { name: en["menu.title"], exact: true }),
  ).toHaveCount(0);

  // What was saved is still there after a reload.
  await page.reload();
  await expect(page.getByRole("switch", { name: "Available: Masala Dosa" })).not.toBeChecked();
  await expect(page.getByLabel("When unavailable: Masala Dosa")).toHaveValue("hide");
  await expect(page.getByText("₹35")).toBeVisible();
  await expectAccessible(page);
});
