import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { inOnboarding, teamChangeEmailDue } from "../lib/db";
import { ADMIN_ORIGIN, APP_ORIGIN, SEED_PASSWORD, USERS } from "../lib/env";
import { clearMail, mailCount, subjectsFor, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal, sendMenu } from "../lib/ui";

const ADMIN = "admin@example.test";
const MANAGER = "manager@example.test";

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

// The time now in India time, as a datetime-local value.
function istNow(): string {
  return new Date(Date.now() + 5.5 * 3_600_000).toISOString().slice(0, 16);
}

// One dish of E2E Cafe in the team's menu editor.
async function teamDish(page: Page, name: string): Promise<void> {
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await page.getByRole("link", { name, exact: true }).click();
  await expect(page.getByRole("heading", { name: en["item.title_edit"] })).toBeVisible();
}

// The team prepares a new restaurant's menu, the Owner approves it once, and after that the team
// changes it only on the restaurant's recorded request, which the Owner is told (D-143, D-144).
test("onboarding-approval", async ({ page }) => {
  test.setTimeout(150_000);
  inOnboarding("e2e-cafe", []);

  await loginInternal(page, ADMIN);
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await sendMenu(page);
  await expectAccessible(page);

  // One email for the Owner and one for the Manager; none for Staff or anyone else.
  const mail = await waitForMail(USERS.owner);
  await waitForMail(MANAGER);
  expect(await subjectsFor(USERS.owner)).toHaveLength(1);
  expect(await subjectsFor(MANAGER)).toHaveLength(1);
  expect(await subjectsFor(USERS.staff)).toHaveLength(0);
  expect(await mailCount()).toBe(2);
  const link = /https:\/\/[^\s"<>]+\/r\/[0-9a-f-]+\/menu\/approve/.exec(mail.text)?.[0] ?? "";
  expect(link.startsWith(APP_ORIGIN), "the approval link in the email").toBe(true);

  // The team's queue shows the request.
  await page.getByRole("link", { name: en["reviews.title"], exact: true }).click();
  await page.getByLabel(en["admin.field.assignee"]).selectOption("any");
  const queued = page.getByRole("listitem").filter({ hasText: "E2E Cafe" });
  await expect(queued).toHaveCount(1);
  await expectAccessible(page);

  // The Owner opens the link signed out, signs in, lands on the menu and asks for a change.
  await page.goto(link);
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
  await page.getByLabel(en["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(en["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
  await expect(page).toHaveURL(link);
  await expect(page.getByRole("heading", { level: 3, name: "Masala Dosa" })).toBeVisible();
  await expectAccessible(page);
  await page
    .getByRole("button", {
      name: fill(en["menu_approval.add_comment"], { name: "Masala Dosa" }),
    })
    .click();
  await page
    .getByLabel(fill(en["menu_approval.comment"], { name: "Masala Dosa" }))
    .fill("Please say that it is served with chutney.");
  await expectAccessible(page);
  await clearMail();
  await page.getByRole("button", { name: en["menu_approval.changes"] }).click();
  await expect(page.getByText(en["menu_approval.sent_back"])).toBeVisible();
  await waitForMail(ADMIN);

  // The team reads the comment, corrects the dish and sends the menu again.
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await teamDish(page, "Masala Dosa");
  await expect(page.getByText("Please say that it is served with chutney.")).toBeVisible();
  await page.getByLabel(en["item.description"]).fill("Served with chutney.");
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  // Until the restaurant approves, what the team saves is a draft.
  await expect(page.getByText(en["item.saved"])).toBeVisible();
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await sendMenu(page);

  // The Owner confirms the diet and allergen details and approves the whole menu.
  await page.goto(link);
  await expect(page.getByText("Served with chutney.")).toBeVisible();
  for (const name of ["Masala Dosa", "Filter Coffee"]) {
    await page.getByLabel(fill(en["menu_approval.tick"], { name })).check();
  }
  await expectAccessible(page);
  await page.getByRole("button", { name: en["menu_approval.approve"] }).click();
  await expect(page.getByText(en["menu_approval.approved"])).toBeVisible();
  await expectAccessible(page);

  // Without a recorded request the team cannot save.
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await teamDish(page, "Filter Coffee");
  await expect(page.getByText(en["change_request.locked"])).toBeVisible();
  await expect(page.getByRole("button", { name: en["item.save"], exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: en["prices.save"] })).toBeDisabled();
  await expectAccessible(page);

  // With one, the price is saved.
  await page.getByLabel(en["change_request.asked_by"]).fill("Test Owner");
  await page.getByLabel(en["change_request.when"]).fill(istNow());
  await page.getByLabel(en["change_request.note"]).fill("Asked on the phone for the new price.");
  await page.getByRole("button", { name: en["change_request.record"] }).click();
  await expect(page.getByRole("button", { name: en["change_request.new"] })).toBeVisible();
  await clearMail();
  await page.getByLabel("Amount in rupees for price 1").fill("35");
  await page.getByRole("button", { name: en["prices.save"] }).click();
  await expect(page.getByText(en["prices.saved"])).toBeVisible();
  await expectAccessible(page);

  // The Owner is told by email and in the dashboard.
  teamChangeEmailDue();
  const told = await waitForMail(USERS.owner);
  expect(told.text).toContain("Filter Coffee: price changed");
  expect(await mailCount()).toBe(1);
  await page.goto(`${APP_ORIGIN}/`);
  await expectHome(page, "restaurant");
  const notice = page.getByRole("listitem").filter({ hasText: en["notices.kind.price"] });
  await expect(notice).toContainText(fill(en["notices.from_to"], { from: "₹30", to: "₹35" }));
  await expect(notice).toContainText("Test Owner");
  await expectAccessible(page);
});
