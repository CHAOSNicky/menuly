import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { expect, test } from "../lib/test";
import { listEveryone, loginInternal } from "../lib/ui";

// The Menuly Admin invites Staff to E2E Cafe from the admin page and cannot change the
// Owner's row; Support has no member controls (D-101 (e)).
test("admin-members", async ({ page, browser }) => {
  await loginInternal(page, "admin@example.test");
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "E2E Cafe" })).toBeVisible();
  const members = page.getByRole("region", { name: en["members.title"], exact: true });
  await expect(members.getByRole("cell", { name: "owner@example.test" })).toBeVisible();

  // The Owner's row has neither a role choice nor a remove button.
  const ownerRow = members.getByRole("row").filter({ hasText: "owner@example.test" }).first();
  await expect(ownerRow.getByRole("button", { name: en["members.remove"] })).toHaveCount(0);
  await expect(ownerRow.getByRole("combobox")).toHaveCount(0);
  await expectAccessible(page);

  await members.getByLabel(en["members.invite.email"]).fill("admin-invited@example.test");
  await members.getByLabel(en["members.invite.name"]).fill("Admin Invited");
  await members.getByLabel(en["members.invite.role"], { exact: true }).selectOption("staff");
  await members.getByRole("button", { name: en["members.invite.send"] }).click();
  await expect(members.getByRole("status")).toHaveText(en["members.invite.sent"]);
  await expect(members.getByRole("cell", { name: "admin-invited@example.test" })).toBeVisible();
  await expectAccessible(page);

  // Support reads the restaurant but gets no member controls.
  const context = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const support = await context.newPage();
    await loginInternal(support, "support@example.test");
    await listEveryone(support);
    await support.getByRole("link", { name: "E2E Cafe" }).click();
    await expect(support.getByRole("heading", { level: 1, name: "E2E Cafe" })).toBeVisible();
    await expect(support.getByRole("heading", { name: en["members.title"] })).toHaveCount(0);
    await expect(support.getByRole("button", { name: en["members.invite.send"] })).toHaveCount(0);
    await expect(support.getByRole("button", { name: en["admin.detail.save"] })).toHaveCount(0);
    await expect(support.getByLabel(en["admin.slug.new"])).toHaveCount(0);
    await expectAccessible(support);
  } finally {
    await context.close();
  }
});
