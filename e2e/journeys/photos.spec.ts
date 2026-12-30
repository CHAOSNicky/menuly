import type { Locator, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, USERS } from "../lib/env";
import { drawnJpeg, jpegFile, sideways } from "../lib/pictures";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal } from "../lib/ui";

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

// The time now in India time, as a datetime-local value.
const istNow = () => new Date(Date.now() + 330 * 60_000).toISOString().slice(0, 16);

const picture = (scope: Page | Locator, dish: string) =>
  scope.getByRole("img", { name: fill(en["photo.alt"], { dish }) });

// A saved picture that arrived: its size, as the browser shows it.
async function sizeOf(image: Locator): Promise<{ width: number; height: number }> {
  await image.scrollIntoViewIfNeeded();
  await expect
    .poll(() => image.evaluate((e: HTMLImageElement) => e.complete && e.naturalWidth > 0))
    .toBe(true);
  return image.evaluate((e: HTMLImageElement) => ({
    width: e.naturalWidth,
    height: e.naturalHeight,
  }));
}

// The Owner adds a photo on a dish's page, then three at once on the Photos page, one of them
// taken sideways. The pictures stay after a reload and are shown to signed-in people only.
test("photos: the restaurant", async ({ page, browser }) => {
  test.setTimeout(120_000);
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  const home = page.url();

  await page.goto(`${home}/menu`);
  await page.getByRole("link", { name: "Masala Dosa", exact: true }).click();
  await expect(page.getByRole("heading", { name: en["item.title_edit"] })).toBeVisible();
  await page
    .getByLabel(en["photo.add"])
    .setInputFiles(jpegFile("dosa.jpg", await drawnJpeg(page, "Dosa")));
  await page.getByRole("checkbox", { name: en["photo.tick_one"] }).check();
  await expect(page.getByText(en["upload.ready"])).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByLabel(en["photo.change"])).toBeVisible();
  await sizeOf(picture(page, "Masala Dosa"));
  await expectAccessible(page);

  await page.goto(`${home}/photos`);
  await expect(page.getByRole("heading", { name: en["photo.page.title"] })).toBeVisible();
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: en["photo.page.add"] }).click();
  await (
    await chooser
  ).setFiles([
    jpegFile("one.jpg", await drawnJpeg(page, "One")),
    jpegFile("two.jpg", await drawnJpeg(page, "Two")),
    jpegFile("three.jpg", sideways(await drawnJpeg(page, "Sideways"))),
  ]);
  for (const [file, dish] of [
    ["one.jpg", "Masala Dosa"],
    ["two.jpg", "Filter Coffee"],
    ["three.jpg", "Chef's Special"],
  ] as const) {
    await page.getByLabel(fill(en["photo.page.dish"], { file })).selectOption({ label: dish });
  }
  await page.getByRole("checkbox", { name: en["photo.tick_many"] }).check();
  await expect(
    page.getByText(fill(en["photo.page.progress"], { ready: "3", total: "3" })),
  ).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["save.not_live"])).toBeVisible();

  await page.reload();
  for (const dish of ["Masala Dosa", "Filter Coffee"]) {
    const size = await sizeOf(picture(page, dish));
    expect(size.width).toBeGreaterThan(size.height);
  }
  // The sideways picture is upright.
  const turned = await sizeOf(picture(page, "Chef's Special"));
  expect(turned.height).toBeGreaterThan(turned.width);
  await expectAccessible(page);

  const address = await picture(page, "Filter Coffee").evaluate((e: HTMLImageElement) => e.src);
  const signedOut = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const answer = await signedOut.request.get(address, { maxRedirects: 0 });
    expect(answer.status()).toBe(401);
  } finally {
    await signedOut.close();
  }
});

// After onboarding the team saves photos only on the restaurant's recorded request (D-144), with
// their source and checklist and the confirmed rights.
test("photos: the team on a recorded request", async ({ page }) => {
  test.setTimeout(120_000);
  await loginInternal(page, "admin@example.test");
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await page.getByRole("link", { name: en["photo.page.title"], exact: true }).click();
  // The restaurant's page, on screen until this one is drawn, has the same sentence twice.
  await expect(page.getByRole("heading", { name: en["photo.page.title"] })).toBeVisible();
  await expect(page.getByText(en["change_request.locked"])).toBeVisible();
  await expect(page.getByRole("button", { name: en["photo.page.add"] })).toBeDisabled();
  await expectAccessible(page);

  await page.getByLabel(en["change_request.asked_by"]).fill("Test Owner");
  await page.getByLabel(en["change_request.when"]).fill(istNow());
  await page.getByLabel(en["change_request.note"]).fill("Sent a photo of the dosa.");
  await page.getByRole("button", { name: en["change_request.record"] }).click();
  await expect(page.getByRole("button", { name: en["change_request.new"] })).toBeVisible();

  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: en["photo.page.add"] }).click();
  await (await chooser).setFiles(jpegFile("dosa.jpg", await drawnJpeg(page, "Dosa")));
  await page
    .getByLabel(fill(en["photo.page.dish"], { file: "dosa.jpg" }))
    .selectOption({ label: "Masala Dosa" });
  await page.getByRole("radio", { name: en["photo.source.restaurant_original"] }).check();
  for (const point of [
    "actual_dish",
    "no_added_or_removed_ingredients",
    "no_portion_change",
    "no_material_change",
  ] as const) {
    await page.getByRole("checkbox", { name: en[`photo.check.${point}`] }).check();
  }
  await page.getByRole("checkbox", { name: en["photo.rights_one"] }).check();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(page.getByText(en["photo.saved"])).toBeVisible();
  await sizeOf(picture(page, "Masala Dosa"));
  await expectAccessible(page);
});
