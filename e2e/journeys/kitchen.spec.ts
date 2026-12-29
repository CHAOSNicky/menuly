import { en } from "../../packages/i18n/src/en";
import { kn } from "../../packages/i18n/src/kn";
import { expectAccessible } from "../lib/a11y";
import { OwnerApi } from "../lib/api";
import { approveEnglish, taxIncluded } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { inEveryLanguage, LOCALES, STRINGS } from "../lib/languages";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, sidebar } from "../lib/ui";

const fill = (value: string, params: Record<string, string>) =>
  Object.entries(params).reduce<string>((s, [k, v]) => s.replace(`{${k}}`, v), value);
const text = (key: keyof typeof en, params: Record<string, string> = {}) => fill(en[key], params);

// An order reaches the kitchen screen, is made and served; a portion to pack and a
// cancelled dish show, and "being made" ends the right to cancel of Staff (D-196).
test("kitchen: an order is made on the kitchen screen", async ({ page, browser }) => {
  approveEnglish(["Masala Dosa", "Filter Coffee", "Chef's Special"]);
  taxIncluded("e2e-cafe");
  const owner = await OwnerApi.login(USERS.owner);
  try {
    await owner.addTables(["Table 1", "Table 2"]);
    await owner.startOrdering();

    // The Owner picks the kitchen's language; Staff keep their own everywhere else.
    const bosses = await browser.newContext({
      ignoreHTTPSErrors: true,
      viewport: page.viewportSize(),
    });
    const boss = await bosses.newPage();
    await fillLogin(boss, APP_ORIGIN, USERS.owner);
    await expectHome(boss, "restaurant");
    await boss.goto(`${boss.url()}/tables`);
    await boss.getByRole("radio", { name: "ಕನ್ನಡ" }).check();
    await boss.getByRole("button", { name: en["tables.save_kitchen_language"] }).click();
    await expect(boss.getByText(en["tables.saved"])).toBeVisible();
    await expectAccessible(boss);

    await fillLogin(page, APP_ORIGIN, USERS.staff);
    await expectHome(page, "restaurant");
    const home = page.url();
    await (await sidebar(page)).getByRole("link", { name: en["kitchen.title"] }).click();
    await expect(page.getByRole("heading", { level: 1, name: kn["kitchen.title"] })).toBeVisible();
    await expect(page.getByText(kn["kitchen.empty"])).toBeVisible();
    await expect(page.getByRole("navigation")).toHaveCount(0);
    await page.getByRole("button", { name: kn["ordering.sound_on"] }).click();
    await expectAccessible(page);

    // Three coffees by hand, one of them then marked to pack on the live page.
    const counter = await page.context().newPage();
    const order = async () => {
      await counter.goto(`${home}/orders/new`);
      const coffee = counter.getByRole("button", {
        name: text("ordering.take.add_dish", { dish: "Filter Coffee" }),
      });
      for (let i = 0; i < 3; i++) await coffee.click();
      await counter.getByLabel(en["ordering.take.table"], { exact: true }).selectOption("Table 2");
      await counter.getByRole("button", { name: en["ordering.take.send"] }).click();
      await expect(counter.getByText(en["ordering.take.sent"])).toBeVisible();
      await counter.goto(`${home}/orders`);
    };
    await order();
    await counter
      .getByRole("combobox", { name: text("ordering.to_pack_of", { dish: "Filter Coffee" }) })
      .selectOption("1");

    await expect(page.getByText("1 × Filter Coffee")).toBeVisible();
    await expect(page.getByText("2 × Filter Coffee")).toBeVisible();
    await expect(page.getByText(kn["kitchen.pack"], { exact: true })).toBeVisible();
    await expectAccessible(page);

    // The cook starts the portion to pack: Staff can no longer cancel it, the Owner can.
    const packed = `Filter Coffee, ${kn["kitchen.pack"]}`;
    const cancel = text("ordering.cancel_dish", { dish: "Filter Coffee" });
    await page
      .getByRole("button", { name: fill(kn["kitchen.start_of"], { dish: packed }) })
      .click();
    await expect(page.getByText(kn["kitchen.being_made"])).toBeVisible();
    await counter.reload();
    await expect(counter.getByRole("button", { name: cancel })).toHaveCount(1);

    await boss.goto(`${home}/orders`);
    await expect(boss.getByRole("button", { name: cancel })).toHaveCount(2);
    await boss.getByRole("button", { name: cancel }).last().click();
    await boss.getByRole("radio", { name: en["ordering.reason.sold_out"] }).check();
    await boss.getByRole("button", { name: en["ordering.cancel_this"] }).click();
    await expect(boss.getByRole("button", { name: cancel })).toHaveCount(1);
    await bosses.close();

    await expect(page.getByText(kn["kitchen.cancelled"])).toBeVisible();
    await expectAccessible(page);
    await page.getByRole("button", { name: new RegExp(`^${kn["kitchen.seen"]}`) }).click();
    await expect(page.getByText(kn["kitchen.cancelled"])).toHaveCount(0);

    // Start, undo, then the whole order.
    const all = (key: keyof typeof en) =>
      page.getByRole("button", { name: fill(kn[key], { order: "Table 2" }) });
    await all("kitchen.start_all_of").click();
    await page.getByRole("button", { name: new RegExp(`^${kn["kitchen.undo"]}`) }).click();
    await all("kitchen.start_all_of").click();
    await all("kitchen.all_ready_of").click();
    await page.getByText(fill(kn["kitchen.done_title"], { n: "1" })).click();
    await expectAccessible(page);

    await counter.reload();
    await expect(counter.getByText(en["ordering.order_ready"])).toBeVisible();
    await expectAccessible(counter);
    await counter.getByRole("button", { name: en["ordering.serve"] }).click();
    await expect(page.getByText(kn["kitchen.empty"])).toBeVisible();

    // A tablet: two columns, nothing wider than the screen.
    await order();
    await order();
    const size = page.viewportSize();
    if (size && size.width > 360) await page.setViewportSize({ width: 800, height: 1000 });
    await expect(page.getByRole("heading", { name: "Table 2" })).toHaveCount(2);

    // Far down a long page, a lost connection is still told in sight.
    const tablet = page.viewportSize() ?? { width: 800, height: 1000 };
    await page.setViewportSize({ width: tablet.width, height: 300 });
    await page.keyboard.press("End");
    await page.context().setOffline(true);
    await expect(page.getByText(kn["ordering.lost"])).toBeInViewport();
    await expectAccessible(page);
    await page.context().setOffline(false);
    await page.setViewportSize(tablet);

    let next = 0;
    await inEveryLanguage(page, USERS.staff, "kitchen", `${home}/kitchen`, async () => {
      const locale = LOCALES[next++] ?? "en";
      await owner.setKitchenLanguage(locale);
      await expect(
        page.getByRole("heading", { level: 1, name: STRINGS[locale]["kitchen.title"] }),
      ).toBeVisible();
    });
  } finally {
    await owner.dispose();
  }
});
