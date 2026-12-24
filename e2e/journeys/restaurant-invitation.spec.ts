import { en } from "../../packages/i18n/src/en";
import { hi } from "../../packages/i18n/src/hi";
import { OwnerApi } from "../lib/api";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, NEW_PASSWORD, USERS } from "../lib/env";
import { clearMail, tokenLink, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

const INVITEE = "e2e-invitee@example.test";

// The Owner invites a Staff user (by API: T6 builds the screen). The email
// carries the link with the token in the fragment; no second factor is
// asked of a restaurant user (D-36).
test("restaurant-invitation", async ({ page }) => {
  const owner = await OwnerApi.login(USERS.owner);
  try {
    await owner.invite(INVITEE, "E2E Invitee", "staff");
  } finally {
    await owner.dispose();
  }

  const mail = await waitForMail(INVITEE);
  expect(mail.subject).toBeTruthy();
  expect(mail.text).toContain("You are invited to a Menuly dashboard");
  expect(mail.text).not.toMatch(/[ಀ-೿]/); // no language picked: English
  const link = tokenLink(mail.text, "invite");
  expect(link.startsWith(`${APP_ORIGIN}/invite#token=`)).toBe(true);

  await page.goto(link);
  await expect(page.getByRole("heading", { name: en["auth.invite.title"] })).toBeVisible();
  // The token is cleared from the address before the request is sent.
  await expect(page).not.toHaveURL(/token=/);
  expect(await page.evaluate(() => window.location.hash)).toBe("");
  await page.getByLabel(en["auth.password.label"]).fill(NEW_PASSWORD);
  await expectAccessible(page);
  await page.getByRole("button", { name: en["auth.invite.submit"] }).click();
  await expect(page.getByRole("status")).toHaveText(en["auth.invite.done_new"]);
  expect(page.url()).not.toContain("token=");
  await expectAccessible(page);

  await fillLogin(page, APP_ORIGIN, INVITEE, NEW_PASSWORD);
  await expectHome(page, "restaurant");
  // The only restaurant opens by itself.
  await expect(page).toHaveURL(new RegExp(`^${APP_ORIGIN}/r/[0-9a-f-]{36}$`));
  await expectAccessible(page);
});

// R28: a person who is already signed in opens an invitation to a second restaurant
// in the same browser and accepts it ("I already have a Menuly account"). The
// browser's client holds the session's CSRF token, yet the pre-session accept route
// wants "1". The seed has two restaurants: e2e-cafe's Owner invites the person
// first (a new account, set up and signed in here), then e2e-bistro's Owner
// (USERS.otherOwner) invites the same email.
test("restaurant-invitation: a signed-in user accepts an invitation to another restaurant", async ({
  page,
}) => {
  const MEMBER = "e2e-second-restaurant@example.test";
  const cafe = await OwnerApi.login(USERS.owner);
  try {
    await cafe.invite(MEMBER, "E2E Member", "staff");
  } finally {
    await cafe.dispose();
  }
  await page.goto(tokenLink((await waitForMail(MEMBER)).text, "invite"));
  await page.getByLabel(en["auth.password.label"]).fill(NEW_PASSWORD);
  await page.getByRole("button", { name: en["auth.invite.submit"] }).click();
  await expect(page.getByRole("status")).toHaveText(en["auth.invite.done_new"]);
  await fillLogin(page, APP_ORIGIN, MEMBER, NEW_PASSWORD);
  await expectHome(page, "restaurant");

  await clearMail();
  const bistro = await OwnerApi.login(USERS.otherOwner);
  try {
    await bistro.invite(MEMBER, "E2E Member", "staff");
  } finally {
    await bistro.dispose();
  }
  await page.goto(tokenLink((await waitForMail(MEMBER)).text, "invite"));
  await expect(page.getByRole("heading", { name: en["auth.invite.title"] })).toBeVisible();
  await page.getByLabel(en["auth.invite.existing"]).check();
  await page.getByRole("button", { name: en["auth.invite.submit"] }).click();
  await expect(page.getByRole("status")).toHaveText(en["auth.invite.done_existing"]);
});

// The inviter picks the language: the email and the page it opens are in it.
test("restaurant-invitation: a person invited in Hindi", async ({ page }) => {
  const owner = await OwnerApi.login(USERS.owner);
  try {
    await owner.invite(INVITEE, "E2E Invitee", "staff", "hi");
  } finally {
    await owner.dispose();
  }

  const mail = await waitForMail(INVITEE);
  expect(mail.subject).toBe("आपको Menuly पर आमंत्रित किया गया है");
  expect(mail.text).toContain("नमस्ते,");
  const link = tokenLink(mail.text, "invite");
  expect(link).toContain("&lang=hi");

  await page.goto(link);
  await expect(page.getByRole("heading", { name: hi["auth.invite.title"] })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await expect(page).not.toHaveURL(/token=/);
  await page.getByLabel(hi["auth.password.label"]).fill(NEW_PASSWORD);
  await expectAccessible(page);
  await page.getByRole("button", { name: hi["auth.invite.submit"] }).click();
  await expect(page.getByRole("status")).toHaveText(hi["auth.invite.done_new"]);

  // The new account keeps it, also in a login that names no language.
  await page.evaluate(() => localStorage.clear());
  await fillLogin(page, APP_ORIGIN, INVITEE, NEW_PASSWORD);
  await expectHome(page, "restaurant", { locale: "hi" });
});
