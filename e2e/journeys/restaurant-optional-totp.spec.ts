import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, SEED_PASSWORD, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { totpCode } from "../lib/totp";
import { expectHome, fillLogin, logout } from "../lib/ui";

// A restaurant user may turn two-step verification on (D-36); once on, login asks for it.
test("restaurant-optional-totp", async ({ page }) => {
  await fillLogin(page, APP_ORIGIN, USERS.staff);
  await expectHome(page, "restaurant");

  await page.goto(`${APP_ORIGIN}/totp/enrol`);
  await expect(page.getByRole("heading", { name: en["auth.enrol.title"] })).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel(en["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: en["common.continue"] }).click();
  await expect(page.getByRole("img", { name: en["auth.enrol.qr_alt"] })).toBeVisible();
  const secret = (await page.locator(".auth-secret").textContent()) ?? "";
  expect(secret).toMatch(/^[A-Z2-7]{16,}$/);
  await expectAccessible(page);
  await page.getByLabel(en["auth.enrol.confirm_label"]).fill(totpCode(secret));
  await page.getByRole("button", { name: en["auth.enrol.confirm_submit"] }).click();

  await expect(page.getByRole("heading", { name: en["auth.recovery.title"] })).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel(en["auth.recovery.stored"]).check();
  await page.getByRole("button", { name: en["common.continue"] }).click();
  await expectHome(page, "restaurant");
  await logout(page);

  await fillLogin(page, APP_ORIGIN, USERS.staff);
  await expect(page.getByRole("heading", { name: en["auth.totp.verify_title"] })).toBeVisible();
  await expectAccessible(page);
  // The code of the enrolment's time step is spent; the next step's code is
  // inside the one step of skew the API accepts.
  await page.getByLabel(en["auth.totp.code_label"]).fill(totpCode(secret, 1));
  await page.getByRole("button", { name: en["auth.totp.verify_submit"] }).click();
  await expectHome(page, "restaurant");
});
