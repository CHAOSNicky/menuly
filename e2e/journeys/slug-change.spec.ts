import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { ADMIN_ORIGIN, DOMAIN, HTTPS_PORT } from "../lib/env";
import { expect, test } from "../lib/test";
import { listEveryone, loginInternal } from "../lib/ui";
import type { Response } from "@playwright/test";

const host = (slug: string) => `https://${slug}.${DOMAIN}:${HTTPS_PORT}`;
// The address the API gives a restaurant: the production form, without the local port.
const address = (slug: string) => `https://${slug}.${DOMAIN}`;

// The Menuly Admin renames E2E Bistro. Both the seeded old address and the one just
// retired answer with a permanent redirect to the new host (through Caddy and the API's
// host check), and no restaurant can take either again (D-02).
test("slug-change", async ({ page }) => {
  await loginInternal(page, "admin@example.test");
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Bistro" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "E2E Bistro" })).toBeVisible();
  await expect(page.getByText("e2e-bistro-old", { exact: true })).toBeVisible();
  await expectAccessible(page);

  await page.getByLabel(en["admin.slug.new"]).fill("e2e-bistro-two");
  await page.getByRole("button", { name: en["admin.slug.change"] }).click();
  const dialog = page.getByRole("alertdialog", { name: en["admin.slug.confirm.title"] });
  await expect(dialog).toContainText(address("e2e-bistro"));
  await expect(dialog).toContainText(address("e2e-bistro-two"));
  await expect(dialog).toContainText("forever");
  await expectAccessible(page);
  await dialog.getByRole("button", { name: en["admin.slug.confirm.yes"] }).click();
  await expect(page.getByText(en["admin.slug.changed"])).toBeVisible();
  await expect(page.getByRole("link", { name: address("e2e-bistro-two") })).toBeVisible();
  await expect(page.getByText("e2e-bistro", { exact: true })).toBeVisible(); // now in the history
  await expectAccessible(page);

  // The old addresses redirect permanently, path and query kept; the new one is served.
  for (const old of ["e2e-bistro-old", "e2e-bistro"]) {
    const answers: Response[] = [];
    page.on("response", (response) => answers.push(response));
    const landed = await page.goto(`${host(old)}/menu/today?table=4`);
    page.removeAllListeners("response");
    const first = answers.find((a) => a.url().startsWith(host(old)));
    expect(first?.status(), `${old} answers 301`).toBe(301);
    expect(landed?.url()).toBe(`${host("e2e-bistro-two")}/menu/today?table=4`);
    expect(landed?.status()).toBe(200);
  }

  // A new restaurant cannot take a retired slug, not even the seeded one.
  await page.goto(`${ADMIN_ORIGIN}/restaurants/new`);
  await page.getByLabel(en["admin.create.display_name"]).fill("Another Bistro");
  await page.getByLabel(en["admin.create.slug"]).fill("e2e-bistro-old");
  await page.getByRole("button", { name: en["admin.create.submit"] }).click();
  await expect(page.getByText(en["admin.error.slug_taken"])).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel(en["admin.create.slug"]).fill("Admin");
  await page.getByRole("button", { name: en["admin.create.submit"] }).click();
  await expect(page.getByText(en["admin.error.slug_reserved"])).toBeVisible();
});
