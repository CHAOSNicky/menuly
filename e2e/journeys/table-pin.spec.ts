import type { Browser, Page } from "@playwright/test";
import { strings } from "../../apps/public-menu/src/test-table/strings";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { OwnerApi } from "../lib/api";
import { approveEnglish, mainPhoneDidNotAnswer, taxIncluded } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { LOCALES } from "../lib/languages";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

const guest = strings.en;
const text = (key: keyof typeof en, params: Record<string, string> = {}) =>
  Object.entries(params).reduce<string>((s, [k, v]) => s.replace(`{${k}}`, v), en[key]);

// A guest's phone that scanned the table's QR code.
async function scan(browser: Browser, link: string): Promise<Page> {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "E2E Cafe" })).toBeVisible();
  return page;
}

async function order(phone: Page): Promise<void> {
  await phone
    .getByRole("button", { name: guest.add_dish.replace("{dish}", "Filter Coffee") })
    .click();
  await phone.getByRole("button", { name: guest.send }).click();
}

const pinOf = async (phone: Page): Promise<string> => {
  const shown = phone.getByText(/^\d{4}$/);
  await expect(shown).toBeVisible();
  return (await shown.textContent()) ?? "";
};

// Two phones, the next guests and a waiter at one table: the PIN, Yes, No, a silent first
// phone, a waiter call, closing the table and the next guests (D-124, D-170, D-171).
test("table-pin: phones at a table", async ({ page, browser }) => {
  test.setTimeout(240_000);
  approveEnglish(["Masala Dosa", "Filter Coffee", "Chef's Special"]);
  taxIncluded("e2e-cafe");
  const owner = await OwnerApi.login(USERS.owner);
  let link: string;
  try {
    link = (await owner.addTables(["Table 1"]))[0] ?? "";
    await owner.startOrdering();
  } finally {
    await owner.dispose();
  }

  await fillLogin(page, APP_ORIGIN, USERS.staff);
  await expectHome(page, "restaurant");
  await page.goto(`${page.url()}/orders`);
  await page.getByRole("button", { name: en["ordering.sound_on"] }).click();

  // The first phone orders and reads its PIN out.
  const first = await scan(browser, link);
  await order(first);
  const pin = await pinOf(first);
  await expect(page.getByText(en["ordering.phone_waiting"])).toBeVisible();
  await expectAccessible(page);
  await expectAccessible(first);
  for (const locale of LOCALES) {
    await first.getByRole("combobox").selectOption(locale);
    await expect(first.locator("html")).toHaveAttribute("lang", locale);
    await expectAccessible(first);
  }
  await first.getByRole("combobox").selectOption("en");

  await page.getByRole("button", { name: en["ordering.enter_pin"] }).click();
  await page.getByLabel(en["ordering.pin_label"]).fill(pin);
  await page.getByRole("button", { name: en["ordering.let_in"] }).click();
  await expect(first.getByText(guest.connected)).toBeVisible();

  // With the PIN the first order goes to the kitchen; the next one waits for the staff,
  // who confirm it (D-122, D-170).
  await expect(first.getByText(guest["state.in_kitchen"])).toHaveCount(1);
  await order(first);
  await expect(first.getByText(guest["state.waiting_for_staff"])).toBeVisible();
  await page.getByRole("button", { name: en["ordering.confirm"] }).click();
  await expect(first.getByText(guest["state.in_kitchen"])).toHaveCount(2);

  // The first phone lets the second in, and turns the third away.
  const second = await scan(browser, link);
  await order(second);
  await expect(second.getByText(guest.asking_main)).toBeVisible();
  await expect(first.getByText(guest.question)).toBeVisible();
  await expectAccessible(first);
  await first.getByRole("button", { name: guest.yes, exact: true }).click();
  await expect(second.getByText(guest.connected)).toBeVisible();
  await expect(second.getByText(guest["state.waiting_for_staff"])).toBeVisible();

  const third = await scan(browser, link);
  await order(third);
  await expect(first.getByText(guest.question)).toBeVisible();
  await first.getByRole("button", { name: guest.no, exact: true }).click();
  await expect(third.getByText(guest.ask_staff)).toBeVisible();

  // The first phone stays silent: the next one gets a PIN of its own.
  const fourth = await scan(browser, link);
  await order(fourth);
  await expect(fourth.getByText(guest.asking_main)).toBeVisible();
  mainPhoneDidNotAnswer();
  await pinOf(fourth);

  // A connected phone calls the waiter.
  await first.getByRole("button", { name: guest.call_waiter }).click();
  await expect(page.getByText(text("ordering.calls_waiter", { table: "Table 1" }))).toBeVisible();
  await expectAccessible(page);
  await page
    .getByRole("listitem")
    .filter({ hasText: text("ordering.calls_waiter", { table: "Table 1" }) })
    .getByRole("button", { name: en["ordering.on_my_way"] })
    .click();
  await expect(first.getByText(guest.on_the_way)).toBeVisible();

  // Closing the table ends every phone, and the next guests start with a PIN.
  await page.getByRole("button", { name: en["ordering.close_table"] }).click();
  await page.getByRole("button", { name: text("ordering.close_of", { table: "Table 1" }) }).click();
  await expect(first.getByText(guest.disconnected)).toBeVisible();
  await expect(second.getByText(guest.disconnected)).toBeVisible();
  await expectAccessible(page);

  const next = await scan(browser, link);
  await order(next);
  await pinOf(next);

  for (const phone of [first, second, third, fourth, next]) await phone.context().close();
});
