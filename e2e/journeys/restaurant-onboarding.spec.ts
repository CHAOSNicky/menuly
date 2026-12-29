import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { ADMIN_ORIGIN, APP_ORIGIN, NEW_PASSWORD } from "../lib/env";
import { tokenLink, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { acceptInvitation, expectHome, fillLogin, loginInternal, sidebar } from "../lib/ui";
import type { Browser, Page } from "@playwright/test";

const OWNER = "new-owner@example.test";
const MANAGER = "new-manager@example.test";
const STAFF = "new-staff@example.test";

// A new browser context per person, as in real life: two people never share a session.
async function person(browser: Browser): Promise<{ page: Page; close: () => Promise<void> }> {
  const context = await browser.newContext({ ignoreHTTPSErrors: true });
  return { page: await context.newPage(), close: () => context.close() };
}

async function invite(page: Page, email: string, name: string, role: "manager" | "staff") {
  await (await sidebar(page)).getByRole("link", { name: en["members.title"] }).click();
  await expect(page.getByRole("heading", { level: 2, name: en["members.title"] })).toBeVisible();
  await page.getByLabel(en["members.invite.email"]).fill(email);
  await page.getByLabel(en["members.invite.name"]).fill(name);
  await page.getByLabel(en["members.invite.role"], { exact: true }).selectOption(role);
  await page.getByRole("button", { name: en["members.invite.send"] }).click();
  await expect(
    page.getByRole("status").filter({ hasText: en["members.invite.sent"] }),
  ).toBeVisible();
  await expect(page.getByRole("cell", { name: email })).toBeVisible();
}

// A Menuly Admin creates a restaurant and invites its Owner; the Owner accepts and invites
// a Manager; the Manager accepts, invites Staff and changes the phone; the Staff user sees
// no Members link and the new phone read-only (doc 06 T6).
test("restaurant-onboarding", async ({ page, browser }) => {
  await loginInternal(page, "admin@example.test");
  await page.getByRole("link", { name: en["admin.list.new"] }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["admin.create.title"] }),
  ).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel(en["admin.create.display_name"]).fill("New Cafe");
  await page.getByLabel(en["admin.create.slug"]).fill("new-cafe");
  await page.getByLabel(en["admin.create.owner_toggle"]).check();
  await page.getByLabel(en["admin.create.owner_email"]).fill(OWNER);
  await page.getByLabel(en["admin.create.owner_name"]).fill("New Owner");
  await page.getByRole("button", { name: en["admin.create.submit"] }).click();
  await expect(page.getByRole("heading", { level: 1, name: "New Cafe" })).toBeVisible();
  // The restaurant page: the display name is shown, not editable; the Owner is invited.
  await expect(page.getByLabel(en["admin.create.display_name"])).toHaveCount(0);
  await expect(page.getByText(en["admin.owner.pending"])).toBeVisible();
  await expectAccessible(page);

  // The Owner accepts and lands on the restaurant.
  const ownerMail = await waitForMail(OWNER);
  const owner = await person(browser);
  try {
    await acceptInvitation(owner.page, tokenLink(ownerMail.text, "invite"), NEW_PASSWORD);
    await fillLogin(owner.page, APP_ORIGIN, OWNER, NEW_PASSWORD);
    await expectHome(owner.page, "restaurant", { restaurant: "New Cafe" });
    await expect(
      owner.page.getByRole("link", { name: "https://new-cafe.menuly.localhost" }),
    ).toBeVisible();
    await expectAccessible(owner.page);
    await invite(owner.page, MANAGER, "New Manager", "manager");
    await expectAccessible(owner.page);
  } finally {
    await owner.close();
  }

  // The Manager accepts, invites Staff and changes the restaurant's phone.
  const managerInvitation = tokenLink((await waitForMail(MANAGER)).text, "invite");
  const manager = await person(browser);
  try {
    await acceptInvitation(manager.page, managerInvitation, NEW_PASSWORD);
    await fillLogin(manager.page, APP_ORIGIN, MANAGER, NEW_PASSWORD);
    await expectHome(manager.page, "restaurant", { restaurant: "New Cafe" });
    await invite(manager.page, STAFF, "New Staff", "staff");

    await (await sidebar(manager.page)).getByRole("link", { name: en["contacts.title"] }).click();
    await expect(
      manager.page.getByRole("heading", { level: 1, name: en["contacts.title"] }),
    ).toBeVisible();
    await manager.page.getByLabel(en["contacts.phone"]).fill("98765 43210");
    await expectAccessible(manager.page);
    await manager.page.getByRole("button", { name: en["contacts.save"] }).click();
    await expect(manager.page.getByText(en["contacts.saved"])).toBeVisible();
  } finally {
    await manager.close();
  }

  // The Staff user has no Members link and reads the phone without a form.
  const staffInvitation = tokenLink((await waitForMail(STAFF)).text, "invite");
  const staff = await person(browser);
  try {
    await acceptInvitation(staff.page, staffInvitation, NEW_PASSWORD);
    await fillLogin(staff.page, APP_ORIGIN, STAFF, NEW_PASSWORD);
    await expectHome(staff.page, "restaurant", { restaurant: "New Cafe" });
    await expect(
      (await sidebar(staff.page)).getByRole("link", { name: en["members.title"] }),
    ).toHaveCount(0);
    await (await sidebar(staff.page)).getByRole("link", { name: en["contacts.title"] }).click();
    await expect(staff.page.getByText("+91 98765 43210")).toBeVisible();
    await expect(staff.page.getByRole("button", { name: en["contacts.save"] })).toHaveCount(0);
    await expect(staff.page.getByLabel(en["contacts.phone"])).toHaveCount(0);
    await expectAccessible(staff.page);
    // The members page is closed to Staff by the shell and by the server.
    await staff.page.goto(
      `${APP_ORIGIN}${new URL(staff.page.url()).pathname.replace(/contacts$/, "members")}`,
    );
    await expect(
      staff.page.getByRole("heading", { name: en["shell.forbidden.title"] }),
    ).toBeVisible();
  } finally {
    await staff.close();
  }

  // The admin's list now shows the restaurant (kind test, default).
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await page.getByLabel(en["admin.field.assignee"]).selectOption("all");
  await expect(page.getByRole("link", { name: "New Cafe" })).toBeVisible();
  await expectAccessible(page);
});
