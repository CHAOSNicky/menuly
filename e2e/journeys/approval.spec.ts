import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { addMenulyAdmin, approvalsOf, approvedOffersOf } from "../lib/db";
import { ADMIN_ORIGIN, APP_ORIGIN, USERS } from "../lib/env";
import { mailCount, subjectsFor, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal, logout } from "../lib/ui";

const MANAGER = "manager@example.test";
const SECOND_ADMIN = "admin-two@example.test";

// The page of a restaurant dashboard user's menu (E2E Cafe).
async function ownerMenu(page: Page, email = USERS.owner): Promise<void> {
  await fillLogin(page, APP_ORIGIN, email);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await expect(page.getByRole("heading", { level: 2, name: en["menu.title"] })).toBeVisible();
}

// A Menuly Admin opens E2E Cafe's menu editor.
async function adminCafeMenu(page: Page): Promise<void> {
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "E2E Cafe" })).toBeVisible();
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

async function addItem(page: Page, name: string, amount: string): Promise<void> {
  await page
    .getByRole("region", { name: "Breakfast" })
    .getByRole("link", { name: en["menu.item.add"] })
    .click();
  await expect(page.getByRole("heading", { name: en["item.title_new"] })).toBeVisible();
  await page.getByLabel(en["item.name"], { exact: true }).fill(name);
  await page.getByLabel("Amount in rupees for price 1").fill(amount);
  await page.getByRole("button", { name: en["item.create"] }).click();
  await expect(page.getByRole("link", { name, exact: true })).toBeVisible();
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

// The Menuly team sends two new items for approval; the Owner and the Manager (not Staff)
// are emailed; the Owner approves one and asks for changes on the other (D-35, D-40).
test("team request, owner approves by email link", async ({ page }) => {
  await loginInternal(page, "admin@example.test");
  await adminCafeMenu(page);
  await addItem(page, "Idli", "40");
  await addItem(page, "Vada", "50");
  await expectAccessible(page);

  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await page.getByLabel(en["admin.field.assignee"]).selectOption("all");
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await page.getByRole("link", { name: en["reviews.restaurant.link"] }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["reviews.restaurant.title"] }),
  ).toBeVisible();
  await expect(page.getByText(en["reviews.list.empty"])).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("link", { name: en["reviews.new"] }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["reviews.builder.title_new"] }),
  ).toBeVisible();
  await page.getByLabel(en["reviews.builder.title_field"]).fill("New breakfast items");
  await page.getByLabel(en["admin.field.assignee"]).selectOption({ label: "Menuly Admin" });
  await page.getByRole("checkbox", { name: "Idli" }).check();
  await page.getByRole("checkbox", { name: "Vada" }).check();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["reviews.builder.send"] }).click();
  await expect(page.getByText("New breakfast items").first()).toBeVisible();
  await expect(page.getByText(en["review.state.sent_to_owner"]).first()).toBeVisible();
  await expectAccessible(page);

  // One email for the Owner and one for the Manager; none for Staff or anyone else.
  const ownerMail = await waitForMail(USERS.owner);
  await waitForMail(MANAGER);
  expect(await subjectsFor(USERS.owner)).toHaveLength(1);
  expect(await subjectsFor(MANAGER)).toHaveLength(1);
  expect(await subjectsFor(USERS.staff)).toHaveLength(0);
  expect(await mailCount()).toBe(2);
  const link = /https:\/\/[^\s"<>]+\/r\/[^\s"<>]+\/reviews\/[^\s"<>]+/.exec(ownerMail.text)?.[0];
  expect(link, "the review link in the email").toBeTruthy();
  expect(link).toContain(APP_ORIGIN);

  // The Owner opens the link, signs in, approves Idli and asks for changes on Vada.
  await page.goto(link ?? "");
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
  await page.getByLabel(en["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(en["auth.password.label"]).fill("CHANGE_ME_E2E_PASSWORD");
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
  // Known limit: the link does not survive login. The login lands on the home page (AuthGate
  // has no return path; raised with the founder), which shows the waiting review, so the
  // journey opens the link again. The fixme test below states the expected behaviour.
  await expectHome(page, "restaurant");
  await expect(page.getByRole("link", { name: "Reviews (2 waiting)" }).last()).toBeVisible();
  await page.goto(link ?? "");
  await expect(page.getByRole("button", { name: "Approve: Idli" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Request changes: Vada" })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Approve: Idli" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: en["review.decision.approved"] }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Request changes: Vada" }).click();
  await page.getByLabel("Comment: Vada").fill("Please add the portion size.");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["actions.confirm"] }).click();
  await expect(
    page.getByRole("status").filter({ hasText: en["review.decision.changes_requested"] }),
  ).toBeVisible();
  await expect(page.getByText("Comment: Please add the portion size.")).toBeVisible();
  await expectAccessible(page);

  // The menu read shows the approved name; the other item has none.
  const names = await approvedNames(page);
  expect(names["Idli"]).toBe("Idli");
  expect(names["Vada"]).toBeNull();
  const approvals = approvalsOf("Idli");
  expect(approvals).toHaveLength(1);
  expect(approvals[0]).toMatchObject({
    approver: USERS.owner,
    capacity: "restaurant_approver",
    channel: "in_app_review",
  });

  // The admin queue shows the request as closed with changes requested.
  await page.goto(`${ADMIN_ORIGIN}/reviews`);
  await expect(page.getByRole("heading", { level: 1, name: en["reviews.title"] })).toBeVisible();
  await page.getByLabel(en["reviews.queue.state"]).selectOption("closed");
  const row = page.getByRole("listitem").filter({ hasText: "New breakfast items" });
  await expect(row).toContainText(en["review.state.partially_completed"]);
  await expect(row).toContainText("E2E Cafe");
  await expect(row).toContainText("0 waiting, 1 approved, 1 with changes requested");
  await expectAccessible(page);
});

// The Owner edits a description and approves it in one step (D-11, D-12).
test("owner saves and approves", async ({ page }) => {
  await ownerMenu(page);
  await openItem(page, "Filter Coffee");
  await expect(page.getByText(en["menu.item.draft"])).toBeVisible();
  await page.getByLabel(en["item.description"]).fill("South Indian filter coffee, served hot.");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save_approve"] }).click();
  await expect(page.getByText(en["item.approved"])).toBeVisible();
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

// An allergen change is never recorded as an approval given outside the app; a second Menuly
// Admin, who did not edit it, approves it on the restaurant's behalf with evidence (D-12, D-101).
test("external approval refused for allergens, on behalf with evidence accepted", async ({
  page,
}) => {
  test.setTimeout(180_000);
  addMenulyAdmin(SECOND_ADMIN, "Second Admin");

  // The first admin changes the allergens of Filter Coffee and submits it.
  await loginInternal(page, "admin@example.test");
  await adminCafeMenu(page);
  await openItem(page, "Filter Coffee");
  await page.getByRole("radio", { name: en["allergen.state.contains"], exact: true }).check();
  await page.getByRole("checkbox", { name: en["allergen.milk"], exact: true }).check();
  await page.getByRole("button", { name: en["item.save_draft"] }).click();
  await expect(page.getByText(en["item.saved"])).toBeVisible();
  await page.getByRole("button", { name: en["item.submit"] }).click();
  await expect(page.getByText(en["item.submitted"])).toBeVisible();
  await expect(page.getByText(en["menu.item.state.awaiting_approval"])).toBeVisible();
  const submittedAt = Date.now();
  await logout(page);

  // The second admin: a WhatsApp approval of the Owner is refused for allergens.
  await loginInternal(page, SECOND_ADMIN);
  await adminCafeMenu(page);
  await openItem(page, "Filter Coffee");
  await expect(page.getByRole("region", { name: en["actions.title"] })).toBeVisible();
  await expectAccessible(page);
  const actions = page.getByRole("region", { name: en["actions.title"] });
  await actions.getByRole("button", { name: en["actions.external"] }).click();
  await actions
    .getByLabel(en["actions.approver"])
    .selectOption({ label: "Test Owner (owner@example.test)" });
  await actions.getByLabel(en["evidence.method"]).selectOption("whatsapp");
  // The agreement is read in India time, at the minute: it must not be before the submission
  // (a later minute than the submit one).
  await expect
    .poll(() => Math.floor(Date.now() / 60_000) > Math.floor(submittedAt / 60_000), {
      timeout: 70_000,
    })
    .toBe(true);
  await actions.getByLabel(en["evidence.agreed_at"]).fill(istValue());
  await actions.getByLabel(en["evidence.note"]).fill("Owner agreed on WhatsApp.");
  await expectAccessible(page);
  await actions.getByRole("button", { name: en["actions.confirm"] }).click();
  await expect(actions.getByRole("alert")).toContainText(
    en["item.error.external_not_allowed_dietary"],
  );
  expect(approvalsOf("Filter Coffee")).toHaveLength(0);
  await expectAccessible(page);
  await actions.getByRole("button", { name: en["actions.cancel"] }).click();

  // On behalf with evidence is accepted: the approver is this admin.
  await actions.getByRole("button", { name: en["actions.approve_on_behalf"] }).click();
  await actions.getByLabel(en["evidence.method"]).selectOption("phone");
  await actions
    .getByLabel(en["evidence.agreed_by"])
    .selectOption({ label: "Test Owner (owner@example.test)" });
  await actions.getByLabel(en["evidence.agreed_at"]).fill(istValue());
  await actions
    .getByLabel(en["evidence.note"])
    .fill("Owner confirmed the allergen change by phone.");
  await expectAccessible(page);
  await actions.getByRole("button", { name: en["actions.confirm"] }).click();
  await expect(page.getByText(en["actions.done.approved"])).toBeVisible();
  await expect(page.getByText(en["menu.item.state.approved"], { exact: true })).toBeVisible();
  await expectAccessible(page);

  const approvals = approvalsOf("Filter Coffee");
  expect(approvals).toHaveLength(1);
  expect(approvals[0]).toMatchObject({
    approver: SECOND_ADMIN,
    capacity: "menuly_on_behalf",
    channel: "internal_on_behalf",
    recordedBy: null,
    evidenceMethod: "phone",
    evidenceAgreedBy: USERS.owner,
    evidenceNote: "Owner confirmed the allergen change by phone.",
  });
});

// An offer below the Full price, with an end date, is part of the revision the Owner approves
// (D-20, FR-4.15).
test("offer on a price entry", async ({ page }) => {
  await ownerMenu(page);
  await openItem(page, "Masala Dosa");
  await expect(page.getByText("Regular price: ₹100")).toBeVisible();
  // An offer that is not below the price is refused before anything is approved.
  await page.getByLabel("Offer price in rupees: Full").fill("120");
  await page.getByRole("button", { name: en["item.save_approve"] }).click();
  await expect(page.getByText(en["offers.error.not_below_price"])).toBeVisible();
  expect(approvalsOf("Masala Dosa")).toHaveLength(0);
  await expectAccessible(page);

  await page.getByLabel("Offer price in rupees: Full").fill("85");
  await page.getByLabel(en["offers.to"]).fill(istValue(24 * 30));
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save_approve"] }).click();
  await expect(page.getByText(en["item.approved"])).toBeVisible();
  await expect(page.getByText(en["menu.item.state.approved"], { exact: true })).toBeVisible();
  await expectAccessible(page);

  const offers = approvedOffersOf("Masala Dosa");
  expect(offers).toHaveLength(1);
  expect(offers[0]).toMatchObject({ label: "full", paise: 8500 });
  expect(offers[0]?.validTo).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00Z$/);
  expect(approvalsOf("Masala Dosa")).toHaveLength(1);
});

// Expected behaviour, not built yet: the emailed review link opened signed out, then login,
// lands on that review. AuthGate keeps no return path today (see the comment in the first
// journey), so this stays fixme until it does.
test.fixme("the review link survives login", async ({ page }) => {
  // Setup as in the first journey: a sent review request with the item "Idli"; `link` is the
  // review link of the Owner's email.
  const link = "";
  await page.goto(link);
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
  await page.getByLabel(en["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(en["auth.password.label"]).fill("CHANGE_ME_E2E_PASSWORD");
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
  await expect(page).toHaveURL(link);
  await expect(page.getByRole("button", { name: "Approve: Idli" })).toBeVisible();
});
