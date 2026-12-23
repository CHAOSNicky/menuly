import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

// The Owner turns "Staff may change prices" off: a Staff member who is already signed in loses
// the price editor, and gets it back when the switch is on again (D-115).
test("role-switches", async ({ page, browser }) => {
  const staffContext = await browser.newContext();
  const staff = await staffContext.newPage();
  await fillLogin(staff, APP_ORIGIN, USERS.staff);
  await expectHome(staff, "restaurant");
  await staff.getByRole("link", { name: en["menu.link.quick"] }).click();
  const editPrices = staff.getByRole("button", { name: "Edit prices: Filter Coffee" });
  await expect(editPrices).toBeVisible();

  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await page
    .getByRole("navigation", { name: en["shell.nav.label"] })
    .getByRole("link", { name: en["role_switches.link"] })
    .click();
  const prices = page.getByRole("switch", { name: en["role_switches.staff.prices"] });
  await expect(prices).toBeChecked();
  await expectAccessible(page);
  await prices.click();
  await expect(prices).not.toBeChecked();
  // Enabled again once the server has answered.
  await expect(prices).toBeEnabled();

  await staff.reload();
  await expect(staff.getByRole("switch", { name: "Available: Filter Coffee" })).toBeVisible();
  await expect(editPrices).toHaveCount(0);
  await expectAccessible(staff);

  await prices.click();
  await expect(prices).toBeChecked();
  await expect(prices).toBeEnabled();
  await staff.reload();
  await expect(editPrices).toBeVisible();
  await staffContext.close();
});
