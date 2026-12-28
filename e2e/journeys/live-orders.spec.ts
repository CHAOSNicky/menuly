import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { OwnerApi } from "../lib/api";
import { approveEnglish, taxIncluded } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { inEveryLanguage } from "../lib/languages";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

const text = (key: keyof typeof en, params: Record<string, string> = {}) =>
  Object.entries(params).reduce<string>((s, [k, v]) => s.replace(`{${k}}`, v), en[key]);

// A Staff member takes orders by hand; they appear on the live page, are marked to pack
// and served, and a dish is cancelled with a reason (D-126, D-170).
test("live-orders: an order by hand reaches the live page", async ({ page }) => {
  approveEnglish(["Masala Dosa", "Filter Coffee", "Chef's Special"]);
  taxIncluded("e2e-cafe");
  const owner = await OwnerApi.login(USERS.owner);
  try {
    await owner.addTables(["Table 1", "Table 2"]);
    await owner.startOrdering();
  } finally {
    await owner.dispose();
  }

  await fillLogin(page, APP_ORIGIN, USERS.staff);
  await expectHome(page, "restaurant");
  const home = page.url();
  await page
    .getByRole("navigation", { name: en["shell.nav.label"] })
    .getByRole("link", { name: en["ordering.title"] })
    .click();
  await expect(page.getByText(en["ordering.empty"])).toBeVisible();
  await page.getByRole("button", { name: en["ordering.sound_on"] }).click();
  await expectAccessible(page);

  await page.getByRole("link", { name: en["ordering.take.title"] }).click();
  const coffee = page.getByRole("button", {
    name: text("ordering.take.add_dish", { dish: "Filter Coffee" }),
  });
  await coffee.click();
  await coffee.click();
  await page.getByLabel(en["ordering.take.table"], { exact: true }).selectOption("Table 2");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["ordering.take.send"] }).click();
  await expect(page.getByText(en["ordering.take.sent"])).toBeVisible();

  await page.getByRole("link", { name: en["ordering.take.back"] }).click();
  const order = page.getByRole("listitem").filter({ hasText: "2 × Filter Coffee" }).first();
  await expect(order).toBeVisible();
  await expect(order.getByText(en["ordering.not_paid"])).toBeVisible();
  await page
    .getByRole("combobox", { name: text("ordering.to_pack_of", { dish: "Filter Coffee" }) })
    .selectOption("1");
  await expect(page.getByText("1 × Filter Coffee")).toHaveCount(2);
  await expectAccessible(page);

  // With the Owner's "only Owner and Managers" setting a Staff member cannot cancel,
  // until they are given Counter access (D-126, D-176).
  const cancel = page.getByRole("button", {
    name: text("ordering.cancel_dish", { dish: "Filter Coffee" }),
  });
  const rules = await OwnerApi.login(USERS.owner);
  try {
    await rules.onlyManagersCancel();
    await page.reload();
    await expect(page.getByRole("heading", { name: "Table 2" }).first()).toBeVisible();
    await expect(cancel).toHaveCount(0);
    await rules.giveCounterAccess(USERS.staff);
  } finally {
    await rules.dispose();
  }
  await page.reload();
  await cancel.first().click();
  await page.getByRole("radio", { name: en["ordering.reason.sold_out"] }).check();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["ordering.cancel_this"] }).click();
  await expect(
    page.getByText(text("ordering.cancelled", { reason: en["ordering.reason.sold_out"] })),
  ).toBeVisible();

  await page.getByRole("button", { name: en["ordering.serve"] }).click();
  await page.getByText(text("ordering.served_title", { n: "1" })).click();
  await expect(page.getByRole("button", { name: en["ordering.unserve"] })).toBeVisible();
  await expectAccessible(page);

  await inEveryLanguage(page, USERS.staff, "live-orders", `${home}/orders`);
  await inEveryLanguage(page, USERS.staff, "take-order", `${home}/orders/new`);
});
