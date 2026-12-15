import { en } from "../../packages/i18n/src/en";
import { OwnerApi } from "../lib/api";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, NEW_PASSWORD, USERS } from "../lib/env";
import { tokenLink, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

const INVITEE = "e2e-invitee@example.test";

// The Owner invites a Staff user (by API: T6 builds the screen). The English
// email carries the link with the token in the fragment; no second factor is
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
  expect(mail.text).not.toMatch(/[ಀ-೿]/); // English only (D-103)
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
  await expect(page).toHaveURL(`${APP_ORIGIN}/`);
  await expectAccessible(page);
});
