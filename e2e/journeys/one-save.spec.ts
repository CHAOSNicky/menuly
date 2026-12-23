import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { approvalsOf } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, logout } from "../lib/ui";

const MANAGER = "manager@example.test";

// The Owner changes a dish and presses Save: nothing else is asked of anyone, and the Manager
// sees the new text as approved (D-116).
test("one-save", async ({ page }) => {
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await page.getByRole("link", { name: "Filter Coffee", exact: true }).click();
  await page.getByLabel(en["item.name"], { exact: true }).fill("Degree Filter Coffee");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["save.not_live"])).toBeVisible();
  await expectAccessible(page);
  expect(approvalsOf("Degree Filter Coffee")).toMatchObject([
    { approver: USERS.owner, channel: "in_app_save_and_approve" },
  ]);
  await logout(page);

  await fillLogin(page, APP_ORIGIN, MANAGER);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await expect(page.getByRole("link", { name: "Degree Filter Coffee" })).toBeVisible();
  await page.getByRole("link", { name: "Degree Filter Coffee" }).click();
  await expect(page.getByText(en["menu.item.state.approved"], { exact: true })).toBeVisible();
  await expectAccessible(page);
});
