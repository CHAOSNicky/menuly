import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { setUILocale } from "../lib/db";
import { APP_ORIGIN, NEW_PASSWORD, USERS } from "../lib/env";
import { tokenLink, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

// Resetting the password ends every session of the user.
test("password-reset", async ({ page, browser }) => {
  await page.goto(`${APP_ORIGIN}/login`);
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
  await expectAccessible(page);
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");

  const other = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    let reset = await other.newPage();
    await reset.goto(`${APP_ORIGIN}/reset`);
    await expect(
      reset.getByRole("heading", { name: en["auth.reset_request.title"] }),
    ).toBeVisible();
    await expectAccessible(reset);
    await reset.getByLabel(en["auth.email.label"]).fill(USERS.owner);
    await reset.getByRole("button", { name: en["auth.reset_request.submit"] }).click();
    await expect(reset.getByRole("status")).toHaveText(en["auth.reset_request.sent"]);

    const mail = await waitForMail(USERS.owner);
    const link = tokenLink(mail.text, "reset");
    // The emailed link opens in a new tab, as a click in the mail client does.
    await reset.close();
    reset = await other.newPage();
    await reset.goto(link);
    await expect(
      reset.getByRole("heading", { name: en["auth.reset_complete.title"] }),
    ).toBeVisible();
    await reset.getByLabel(en["auth.password.new_label"]).fill(NEW_PASSWORD);
    await expectAccessible(reset);
    await reset.getByRole("button", { name: en["auth.reset_complete.submit"] }).click();
    await expect(reset.getByRole("status")).toHaveText(en["auth.reset_complete.done"]);
    expect(reset.url()).not.toContain("token=");
    await expectAccessible(reset);

    // The old session is gone.
    await page.reload();
    await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();

    // The new password works, the old one does not.
    await fillLogin(reset, APP_ORIGIN, USERS.owner);
    await expect(reset.getByRole("alert")).toHaveText(en["auth.login.error"]);
    await reset.getByLabel(en["auth.password.label"]).fill(NEW_PASSWORD);
    await reset.getByRole("button", { name: en["auth.login.submit"] }).click();
    await expectHome(reset, "restaurant");
  } finally {
    await other.close();
  }
});

// The email is in the account's language, not the browser's.
test("password-reset: a Tamil user gets the Tamil email", async ({ page }) => {
  setUILocale(USERS.owner, "ta");
  await page.goto(`${APP_ORIGIN}/reset`);
  await page.getByLabel(en["auth.email.label"]).fill(USERS.owner);
  await page.getByRole("button", { name: en["auth.reset_request.submit"] }).click();
  await expect(page.getByRole("status")).toHaveText(en["auth.reset_request.sent"]);

  const mail = await waitForMail(USERS.owner);
  expect(mail.subject).toBe("உங்கள் Menuly கடவுச்சொல்லை மீட்டமைக்கவும்");
  expect(mail.text).toContain("வணக்கம்,");
  expect(tokenLink(mail.text, "reset")).not.toContain("&lang=");
});
