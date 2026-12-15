import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { ADMIN_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { totpCode } from "../lib/totp";
import { expectHome, fillLogin, logout } from "../lib/ui";

// A Platform Owner has no factor yet: login forces enrolment, shows the
// recovery codes once, and a recovery code works exactly once (D-09).
test("internal-first-login", async ({ page }) => {
  await page.goto(`${ADMIN_ORIGIN}/login`);
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
  await expectAccessible(page);
  await fillLogin(page, ADMIN_ORIGIN, USERS.platformOwner);
  await expect(page.getByRole("heading", { name: en["auth.enrol.title"] })).toBeVisible();
  await expect(page.getByRole("img", { name: en["auth.enrol.qr_alt"] })).toBeVisible();
  // The QR is a data: image; it has loaded when the browser gives it a size.
  await expect
    .poll(() =>
      page
        .getByRole("img", { name: en["auth.enrol.qr_alt"] })
        .evaluate((i) => (i as HTMLImageElement).naturalWidth),
    )
    .toBeGreaterThan(0);
  const secret = (await page.locator(".auth-secret").textContent()) ?? "";
  expect(secret).toMatch(/^[A-Z2-7]{16,}$/);
  await expectAccessible(page);

  await page.getByLabel(en["auth.enrol.confirm_label"]).fill(totpCode(secret));
  await page.getByRole("button", { name: en["auth.enrol.confirm_submit"] }).click();

  await expect(page.getByRole("heading", { name: en["auth.recovery.title"] })).toBeVisible();
  const codes = await page.getByRole("listitem").allTextContents();
  expect(codes.length).toBeGreaterThanOrEqual(8);
  await expectAccessible(page);
  await page.getByLabel(en["auth.recovery.stored"]).check();
  await page.getByRole("button", { name: en["common.continue"] }).click();
  await expectHome(page, "admin");
  await expectAccessible(page);
  await logout(page);

  // The second login asks for the second factor; a recovery code answers it once.
  const [first, second] = codes;
  await fillLogin(page, ADMIN_ORIGIN, USERS.platformOwner);
  await expect(page.getByRole("heading", { name: en["auth.totp.verify_title"] })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["auth.totp.use_recovery"] }).click();
  await page.getByLabel(en["auth.totp.recovery_label"]).fill(first ?? "");
  await page.getByRole("button", { name: en["auth.totp.verify_submit"] }).click();
  await expectHome(page, "admin");
  await logout(page);

  await fillLogin(page, ADMIN_ORIGIN, USERS.platformOwner);
  await page.getByRole("button", { name: en["auth.totp.use_recovery"] }).click();
  await page.getByLabel(en["auth.totp.recovery_label"]).fill(first ?? "");
  await page.getByRole("button", { name: en["auth.totp.verify_submit"] }).click();
  await expect(page.getByRole("alert")).toHaveText(en["auth.totp.error_invalid"]);
  await expectAccessible(page);

  // Another unused code still works: only the used one is spent.
  await page.getByLabel(en["auth.totp.recovery_label"]).fill(second ?? "");
  await page.getByRole("button", { name: en["auth.totp.verify_submit"] }).click();
  await expectHome(page, "admin");
});
