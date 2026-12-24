import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { importedDishes } from "../lib/db";
import { FAKE_SARVAM } from "../lib/env";
import { expect, test } from "../lib/test";
import { listEveryone, loginInternal } from "../lib/ui";

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

// The time now in India time, as a datetime-local value.
const istNow = () => new Date(Date.now() + 330 * 60_000).toISOString().slice(0, 16);

// A picture of a printed page, taken from a made-up one.
async function photo(page: Page, heading: string): Promise<Buffer> {
  const printed = await page.context().newPage();
  await printed.setContent(
    `<body style="font:32px sans-serif;width:600px;height:800px"><h1>${heading}</h1></body>`,
  );
  const picture = await printed.screenshot({ type: "jpeg" });
  await printed.close();
  return picture;
}

const row = (page: Page, name: string) =>
  page.getByRole("button", { name: new RegExp(`^${name}`) });

const checked = (page: Page, done: number) =>
  expect(
    page.getByText(fill(en["menuImport.progress"], { done: String(done), total: "6" })),
  ).toBeVisible();

const accept = (page: Page) =>
  page.getByRole("button", { name: en["menuImport.accept"], exact: true }).click();

// The field of the open row, once its row is the one expected.
async function opened(page: Page, name: string): Promise<void> {
  await expect(row(page, name)).toHaveAttribute("aria-expanded", "true");
}

// A Menuly Admin reads a two-page printed menu of E2E Cafe: a HEIC photo and a broken file
// are refused, one page fails at the provider and is read again, a price is corrected, a dish
// rejected, the rest translated into Kannada, accepted and added to the menu on the restaurant's request (D-137, D-144).
test("menu-import", async ({ page }) => {
  // The page and the storage talk over HTTPS only: Safari blocks everything else (mixed content).
  const insecure: string[] = [];
  page.on("request", (request) => {
    const { protocol, origin } = new URL(request.url());
    if (protocol === "http:") insecure.push(origin);
  });
  // The second page is refused once.
  await fetch(`${FAKE_SARVAM}/control?failAfter=1`);
  await loginInternal(page, "admin@example.test");
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await page.getByRole("link", { name: en["menuImport.link"] }).click();
  await expect(page.getByRole("heading", { level: 1, name: en["menuImport.title"] })).toBeVisible();
  await expectAccessible(page);

  await page.getByLabel(en["menuImport.files"]).setInputFiles([
    { name: "page-1.jpg", mimeType: "image/jpeg", buffer: await photo(page, "Dosas") },
    { name: "page-2.jpg", mimeType: "image/jpeg", buffer: await photo(page, "Drinks") },
    { name: "IMG_0001.HEIC", mimeType: "image/heic", buffer: Buffer.from("x") },
    { name: "broken.jpg", mimeType: "image/jpeg", buffer: Buffer.from("not a picture") },
  ]);
  const files = page.getByRole("listitem");
  await expect(files.filter({ hasText: "IMG_0001.HEIC" })).toContainText(
    en["menuImport.error.heic_not_supported"],
  );
  await expect(files.filter({ hasText: "broken.jpg" })).toContainText(
    en["menuImport.rejected.wrong_type"],
  );
  const ready = fill(en["menuImport.file_ready"], { pages: "1" });
  await expect(files.filter({ hasText: "page-1.jpg" })).toContainText(ready);
  await expect(files.filter({ hasText: "page-2.jpg" })).toContainText(ready);
  await page.getByRole("checkbox", { name: en["language.name.kn"] }).check();
  const start = page.getByRole("button", { name: en["menuImport.start"] });
  await expect(start).toBeEnabled();
  await expectAccessible(page);
  await start.click();

  const failure = fill(en["menuImport.page_failed"], {
    page: "2",
    reason: en["menuImport.failure.provider_refused"],
  });
  await expect(page.getByText(failure)).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: en["menuImport.retry_pages"] }).click();
  await expect(row(page, "Badam Milk")).toBeVisible();
  await expect(page.getByText(failure)).toBeHidden();

  // Each section before its dishes; accepting opens the next row.
  await row(page, "Dosas").click();
  await accept(page);
  await checked(page, 1);
  await opened(page, "Masala Dosa");
  await expect(page.getByTestId("mark")).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel(fill(en["menuImport.amount"], { n: "1" })).fill("90");
  await accept(page);
  await checked(page, 2);
  await opened(page, "Set Dosa");
  await page.getByRole("button", { name: en["menuImport.reject"] }).click();
  await checked(page, 3);
  for (const [done, name] of [
    [4, "Drinks"],
    [5, "Filter Coffee"],
    [6, "Badam Milk"],
  ] as const) {
    await opened(page, name);
    await accept(page);
    await checked(page, done);
  }

  // Dosas, Drinks, Filter Coffee and Badam Milk; the rejected dish is not sent, and the
  // printed Kannada name is kept.
  await page
    .getByRole("button", { name: fill(en["menuImport.translate"], { characters: "34" }) })
    .click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["menuImport.step_translations"] }),
  ).toBeVisible();
  await checked(page, 2);
  await expectAccessible(page);
  await row(page, "Dosas").click();
  await expect(
    page.getByRole("textbox", { name: fill(en["menuImport.name"], { language: "Kannada" }) }),
  ).toHaveValue("ಅನುವಾದ");
  for (const [done, name] of [
    [3, "Dosas"],
    [4, "Drinks"],
    [5, "Filter Coffee"],
    [6, "Badam Milk"],
  ] as const) {
    await opened(page, name);
    await accept(page);
    await checked(page, done);
  }
  await expectAccessible(page);

  expect(importedDishes()).toEqual({
    "Masala Dosa": { paise: 9000, state: "accepted" },
    "Set Dosa": { paise: 6000, state: "rejected" },
    "Filter Coffee": { paise: 3000, state: "accepted" },
    "Badam Milk": { paise: 5000, state: "accepted" },
  });

  // E2E Cafe is past onboarding: adding waits for the restaurant's recorded request (D-144).
  // The accepted dishes then go to the menu once, after a confirmation.
  const add = page.getByRole("button", { name: en["menuImport.add.title"] });
  await expect(page.getByText(en["change_request.locked"])).toBeVisible();
  await expect(add).toBeDisabled();
  await page.getByLabel(en["change_request.asked_by"]).fill("Test Owner");
  await page.getByLabel(en["change_request.when"]).fill(istNow());
  await page.getByLabel(en["change_request.note"]).fill("Asked on the phone for the new dishes.");
  await page.getByRole("button", { name: en["change_request.record"] }).click();
  await expect(add).toBeEnabled();
  await expectAccessible(page);
  page.once("dialog", (dialog) => void dialog.accept());
  await add.click();
  await expect(page.getByText(/Added\. Dishes: 3\./)).toBeVisible();
  await expect(page.getByText(en["menuImport.add.told_note"])).toBeVisible();
  await expect(page.getByText(`${en["menuImport.state.applied"]}.`)).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("link", { name: en["menuImport.add.see_menu"] }).click();
  // The new sections hold them; a dish of the same name elsewhere in the menu stays.
  for (const [section, dish] of [
    ["Dosas", "Masala Dosa"],
    ["Drinks", "Filter Coffee"],
    ["Drinks", "Badam Milk"],
  ] as const) {
    await expect(
      page.getByRole("region", { name: section }).getByRole("link", { name: dish }),
    ).toBeVisible();
  }
  await expect(page.getByText("Set Dosa", { exact: true })).toHaveCount(0);
  // The next visit ticks the language the menu now shows.
  await page.goBack();
  await page.getByRole("link", { name: en["menuImport.title"] }).click();
  await expect(page.getByRole("checkbox", { name: en["language.name.kn"] })).toBeChecked();
  expect(insecure).toEqual([]);
});
