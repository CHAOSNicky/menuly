import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { approvalsOf, approvedOffersOf } from "../lib/db";
import { APP_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

// The page of a restaurant dashboard user's menu (E2E Cafe).
async function ownerMenu(page: Page, email = USERS.owner): Promise<void> {
  await fillLogin(page, APP_ORIGIN, email);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await expect(page.getByRole("heading", { level: 2, name: en["menu.title"] })).toBeVisible();
}

async function openItem(page: Page, name: string): Promise<void> {
  await page.getByRole("link", { name, exact: true }).click();
  await expect(page.getByRole("heading", { name: en["item.title_edit"] })).toBeVisible();
}

// The time now in India time, as a datetime-local value (the evidence and offer fields read
// India time), moved by `hours`.
function istValue(hours = 0): string {
  const shifted = new Date(Date.now() + (5.5 + hours) * 3_600_000);
  return shifted.toISOString().slice(0, 16);
}

// The menu read of E2E Cafe as the signed-in Owner sees it: item name to its approved name.
async function approvedNames(page: Page): Promise<Record<string, string | null>> {
  const session = await page.request.get(`${APP_ORIGIN}/api/auth/session`);
  const { memberships } = (await session.json()) as { memberships: { restaurant_id: string }[] };
  const rid = memberships[0]?.restaurant_id ?? "";
  const response = await page.request.get(`${APP_ORIGIN}/api/restaurants/${rid}/menu`);
  const menu = (await response.json()) as {
    categories: {
      items: { name: string | null; approved: { content: { name_en: string } } | null }[];
    }[];
  };
  const out: Record<string, string | null> = {};
  for (const category of menu.categories) {
    for (const item of category.items) {
      out[item.name ?? ""] = item.approved?.content.name_en ?? null;
    }
  }
  return out;
}

// The Owner edits a description and presses Save: it is approved at once (D-116).
test("owner saves and approves", async ({ page }) => {
  await ownerMenu(page);
  await openItem(page, "Filter Coffee");
  await expect(page.getByText(en["menu.item.draft"])).toBeVisible();
  await page.getByLabel(en["item.description"]).fill("South Indian filter coffee, served hot.");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["save.not_live"])).toBeVisible();
  await expect(page.getByText(en["menu.item.state.approved"], { exact: true })).toBeVisible();
  await expectAccessible(page);

  const approvals = approvalsOf("Filter Coffee");
  expect(approvals).toHaveLength(1);
  expect(approvals[0]).toMatchObject({
    approver: USERS.owner,
    capacity: "restaurant_approver",
    channel: "in_app_save_and_approve",
    evidenceMethod: null,
  });
  expect((await approvedNames(page))["Filter Coffee"]).toBe("Filter Coffee");
});

// An offer below the Full price, with an end date, is part of the revision the Owner approves
// (D-20, FR-4.15).
test("offer on a price entry", async ({ page }) => {
  await ownerMenu(page);
  await openItem(page, "Masala Dosa");
  await expect(page.getByText("Regular price: ₹100")).toBeVisible();
  // An offer that is not below the price is refused before anything is approved.
  await page.getByLabel("Offer price in rupees: Full").fill("120");
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["offers.error.not_below_price"])).toBeVisible();
  expect(approvalsOf("Masala Dosa")).toHaveLength(0);
  await expectAccessible(page);

  await page.getByLabel("Offer price in rupees: Full").fill("85");
  await page.getByLabel(en["offers.to"]).fill(istValue(24 * 30));
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["save.not_live"])).toBeVisible();
  await expect(page.getByText(en["menu.item.state.approved"], { exact: true })).toBeVisible();
  await expectAccessible(page);

  const offers = approvedOffersOf("Masala Dosa");
  expect(offers).toHaveLength(1);
  expect(offers[0]).toMatchObject({ label: "full", paise: 8500 });
  expect(offers[0]?.validTo).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00Z$/);
  expect(approvalsOf("Masala Dosa")).toHaveLength(1);
});
