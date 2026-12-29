import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { ADMIN_ORIGIN } from "../lib/env";
import { waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { loginInternal, sidebar } from "../lib/ui";

// The Platform Owner manages the team: invites a Support user, changes a role, resets a
// second factor, disables a user. With only two Platform Owners, the other one cannot be
// disabled (D-50).
test("team", async ({ page }) => {
  await loginInternal(page, "platform-owner@example.test");
  await (await sidebar(page)).getByRole("link", { name: en["admin.team.title"] }).click();
  await expect(page.getByRole("heading", { level: 1, name: en["admin.team.title"] })).toBeVisible();
  const row = (name: string) => page.getByRole("row").filter({ hasText: name });
  await expect(row("Test Support")).toBeVisible();
  await expectAccessible(page);

  await page.getByLabel(en["members.invite.email"]).fill("new-support@example.test");
  await page.getByLabel(en["members.invite.name"]).fill("New Support");
  await page.getByLabel(en["members.invite.role"], { exact: true }).selectOption("support");
  await page.getByRole("button", { name: en["members.invite.send"] }).click();
  await expect(
    page.getByRole("status").filter({ hasText: en["members.invite.sent"] }),
  ).toBeVisible();
  await expect(row("New Support")).toContainText(en["admin.team.status.invited"]);
  const mail = await waitForMail("new-support@example.test");
  expect(mail.text).toContain(`${ADMIN_ORIGIN}/invite#token=`);
  await expectAccessible(page);

  // A role change replaces the roles.
  await page
    .getByLabel(en["members.role.change_for"].replace("{name}", "Test Support"))
    .selectOption("photographer");
  await expect(
    page.getByRole("status").filter({ hasText: en["admin.team.roles_changed"] }),
  ).toBeVisible();
  await expect(
    page.getByLabel(en["members.role.change_for"].replace("{name}", "Test Support")),
  ).toHaveValue("photographer");

  // A second-factor reset asks how the person was verified.
  await row("Test Photographer").getByRole("button", { name: en["admin.team.reset"] }).click();
  await page.getByRole("button", { name: en["admin.team.reset.yes"] }).click();
  await expect(page.getByText(en["admin.team.reset.error"])).toBeVisible();
  await page.getByLabel(en["admin.team.reset.method"]).selectOption("video_call");
  await expectAccessible(page);
  await page.getByRole("button", { name: en["admin.team.reset.yes"] }).click();
  await expect(page.getByText(en["admin.team.reset.done"])).toBeVisible();

  // Disabling a user asks first.
  await row("Test Photographer").getByRole("button", { name: en["admin.team.disable"] }).click();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["admin.team.disable.yes"] }).click();
  await expect(page.getByText(en["admin.team.disabled"])).toBeVisible();
  await expect(row("Test Photographer")).toContainText(en["admin.team.status.disabled"]);

  // The second Platform Owner stays: two is the minimum.
  await row("Platform Owner Two").getByRole("button", { name: en["admin.team.disable"] }).click();
  await page.getByRole("button", { name: en["admin.team.disable.yes"] }).click();
  await expect(page.getByRole("alert")).toHaveText(en["admin.team.error.platform_owner_minimum"]);
  await expect(row("Platform Owner Two")).toContainText(en["admin.team.status.active"]);
  await expectAccessible(page);
});
