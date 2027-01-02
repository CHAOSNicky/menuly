import type { Browser, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { approveEnglish, menuLanguages } from "../lib/db";
import { diner, dish } from "../lib/diner";
import { APP_ORIGIN, DOMAIN, FAKE_SARVAM, HTTPS_PORT, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, sidebar } from "../lib/ui";

const MANAGER = "manager@example.test";
const CAFE = `https://e2e-cafe.${DOMAIN}:${HTTPS_PORT}/`;

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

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

// Each person has a browser of their own, as they would.
async function newPerson(browser: Browser): Promise<Page> {
  const context = await browser.newContext();
  return context.newPage();
}

const row = (page: Page, name: string) =>
  page.getByRole("button", { name: new RegExp(`^${name}`) });

const opened = (page: Page, name: string) =>
  expect(row(page, name)).toHaveAttribute("aria-expanded", "true");

const accept = (page: Page) =>
  page.getByRole("button", { name: en["menuImport.accept"], exact: true }).click();

const reject = (page: Page) =>
  page.getByRole("button", { name: en["menuImport.reject"], exact: true }).click();

const checked = (page: Page, done: number, total: number) =>
  expect(
    page.getByText(fill(en["menuImport.progress"], { done: String(done), total: String(total) })),
  ).toBeVisible();

// From the restaurant's start page to its upload, with these pages read into rows.
async function upload(page: Page, headings: string[]): Promise<void> {
  // The fake reader counts its pages from the first again.
  await fetch(`${FAKE_SARVAM}/control`);
  await page.getByRole("link", { name: en["menuImport.own.link"] }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["menuImport.own.title"] }),
  ).toBeVisible();
  await expectAccessible(page);
  const files = [];
  for (const [i, heading] of headings.entries()) {
    files.push({
      name: `page-${i + 1}.jpg`,
      mimeType: "image/jpeg",
      buffer: await photo(page, heading),
    });
  }
  await page.getByLabel(en["menuImport.files"]).setInputFiles(files);
  const ready = fill(en["menuImport.file_ready"], { pages: "1" });
  for (const { name } of files) {
    await expect(page.getByRole("listitem").filter({ hasText: name })).toContainText(ready);
  }
  const kannada = page.getByRole("checkbox", { name: en["language.name.kn"] });
  await kannada.uncheck();
  await page.getByRole("button", { name: en["menuImport.start"] }).click();
}

const see = (page: Page) => page.getByRole("link", { name: en["menuImport.publish.see"] }).click();

// A menu that was never live: the Owner uploads two pages, corrects a price, marks a dish
// vegetarian, rejects another, adds the rest and publishes (D-202).
test("the Owner puts a first menu online from photos", async ({ browser, page }) => {
  test.setTimeout(180_000);
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  await upload(page, ["Dosas", "Drinks"]);

  await opened(page, "Dosas");
  await accept(page);
  await opened(page, "Masala Dosa");
  await expectAccessible(page);
  await page.getByLabel(fill(en["menuImport.amount"], { n: "1" })).fill("90");
  await page.getByLabel(en["item.dietary"]).selectOption("veg");
  await accept(page);
  await opened(page, "Set Dosa");
  await reject(page);
  for (const [done, name] of [
    [4, "Drinks"],
    [5, "Filter Coffee"],
    [6, "Badam Milk"],
  ] as const) {
    await opened(page, name);
    await accept(page);
    await checked(page, done, 6);
  }
  await see(page);

  // Nothing can be added before the typed details are confirmed (D-117).
  await expect(
    page.getByRole("heading", { level: 1, name: en["menuImport.publish.title"] }),
  ).toBeVisible();
  const add = page.getByRole("button", { name: en["menuImport.add.title"], exact: true });
  await expect(add).toBeDisabled();
  await expectAccessible(page);
  await page.getByLabel(en["dietary.tick"]).check();
  await add.click();
  await expect(page.getByText(/Added\. Dishes: 3\./)).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("link", { name: en["menuImport.publish.then_publish"] }).last().click();
  await page.getByRole("button", { name: en["publishing.publish.button"], exact: true }).click();
  await expect(page.getByText(en["publishing.state.live"])).toBeVisible();

  const guest = await newPerson(browser);
  await guest.goto(CAFE);
  await diner(guest, async () => {
    await expect(dish(guest, "Badam Milk")).toBeVisible({ timeout: 3000 });
  });
  await expect(guest.getByText("₹90", { exact: true })).toBeVisible();
  await expect(dish(guest, "Set Dosa")).toHaveCount(0);
  await dish(guest, "Masala Dosa").click();
  await expect(guest.getByRole("paragraph").filter({ hasText: /^Veg/ })).toBeVisible();
  await expectAccessible(guest);
});

// A live menu: the Manager's upload changes nothing until Publish, a dish that may repeat one
// is shown, and the Manager then writes the new dish in Kannada. Staff have no upload.
test("the Manager adds to a live menu and translates", async ({ browser, page }) => {
  test.setTimeout(180_000);
  approveEnglish(["Masala Dosa", "Filter Coffee"]);
  menuLanguages("e2e-cafe", ["kn"]);
  await fillLogin(page, APP_ORIGIN, MANAGER);
  await expectHome(page, "restaurant");
  await page.getByRole("link", { name: en["publishing.publish.title"] }).click();
  await page.getByRole("button", { name: en["publishing.publish.button"], exact: true }).click();
  await expect(page.getByText(en["publishing.state.live"])).toBeVisible();
  const guest = await newPerson(browser);
  await guest.goto(CAFE);
  await diner(guest, async () => {
    await expect(dish(guest, "Masala Dosa")).toBeVisible({ timeout: 3000 });
  });

  await page.goto(`${APP_ORIGIN}/`);
  await expectHome(page, "restaurant");
  await upload(page, ["Dosas"]);
  await opened(page, "Dosas");
  await accept(page);
  await opened(page, "Masala Dosa");
  await expect(
    page.getByText(fill(en["menuImport.double"], { name: "Masala Dosa" })).first(),
  ).toBeVisible();
  await expectAccessible(page);
  await reject(page);
  await opened(page, "Set Dosa");
  await accept(page);
  await checked(page, 3, 3);
  await guest.reload();
  await expect(dish(guest, "Masala Dosa")).toBeVisible();
  await expect(dish(guest, "Set Dosa")).toHaveCount(0);

  await see(page);
  const publish = page.getByRole("button", {
    name: en["publishing.publish.button"],
    exact: true,
  });
  await expect(publish).toBeEnabled();
  await expectAccessible(page);
  await publish.click();
  await expect(page.getByText(/Added\. Dishes: 1\./)).toBeVisible();
  await expect(page.getByText(en["publishing.state.live"])).toBeVisible();
  await expectAccessible(page);
  await diner(guest, async () => {
    await expect(dish(guest, "Set Dosa")).toBeVisible({ timeout: 3000 });
  });

  await page.getByRole("link", { name: /Kannada/ }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["translation.title"] }),
  ).toBeVisible();
  const entry = page
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { level: 2, name: "Set Dosa", exact: true }) });
  await entry
    .getByRole("textbox", { name: fill(en["translation.field.name"], { language: "Kannada" }) })
    .fill("ಸೆಟ್ ದೋಸೆ");
  await expectAccessible(page);
  await entry.getByRole("button", { name: en["translation.own.save"] }).click();
  await expect(entry.getByText(en["translation.state.approved"], { exact: true })).toBeVisible();
  await diner(guest, async () => {
    await guest.getByRole("button", { name: "ಕನ್ನಡ" }).click({ timeout: 3000 });
    await expect(dish(guest, "ಸೆಟ್ ದೋಸೆ")).toBeVisible({ timeout: 3000 });
  });

  const staff = await newPerson(browser);
  await fillLogin(staff, APP_ORIGIN, USERS.staff);
  await expectHome(staff, "restaurant");
  const rid = /\/r\/([^/]+)/.exec(staff.url())?.[1] ?? "";
  expect(rid).not.toBe("");
  const nav = await sidebar(staff);
  await expect(nav).toBeVisible();
  await expect(staff.getByRole("link", { name: en["menuImport.own.link"] })).toHaveCount(0);
  await staff.goto(`${APP_ORIGIN}/r/${rid}/import`);
  await expect(staff.getByRole("heading", { name: en["shell.forbidden.title"] })).toBeVisible();
  await expectAccessible(staff);
});
