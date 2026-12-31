// A diner and the restaurant's one QR code: the code is downloaded and read, its address
// opens the menu through a language, a dish and the phone's Back, a new price, the search
// setting, a pause and a new address. And the menu without the script.
import { readFileSync } from "node:fs";
import type { Browser, Page } from "@playwright/test";
import jsQR from "jsqr";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { bigMenu } from "../lib/bigMenu";
import { approveEnglish, menuLanguages, realRestaurant } from "../lib/db";
import { ADMIN_ORIGIN, APP_ORIGIN, DOMAIN, HTTPS_PORT, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal } from "../lib/ui";

const host = (slug: string) => `https://${slug}.${DOMAIN}:${HTTPS_PORT}/`;
const CAFE = host("e2e-cafe");
// The public page's words (apps/public-menu and packages/menu-render strings, whose types
// this project cannot load).
const PAUSED = "This menu is not available right now.";
const KANNADA = { menu: "ಮೆನು", back: "ಮೆನುಗೆ ಹಿಂತಿರುಗಿ" };

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

async function newPerson(browser: Browser): Promise<Page> {
  const context = await browser.newContext();
  return context.newPage();
}

// What a diner sees, read again until it holds: a change is there within a minute (PB-6).
async function diner(page: Page, holds: () => Promise<void>): Promise<void> {
  await expect(async () => {
    await page.reload();
    await holds();
  }).toPass({ timeout: 60_000 });
}

// The address a downloaded PNG code holds, read by the browser that would scan it.
async function read(page: Page, file: string): Promise<string> {
  const png = `data:image/png;base64,${readFileSync(file, "base64")}`;
  const size = 512;
  const pixels = await page.evaluate(
    async ({ png, size }) => {
      const image = new Image();
      image.src = png;
      await image.decode();
      const sheet = document.createElement("canvas");
      sheet.width = sheet.height = size;
      const pen = sheet.getContext("2d") as CanvasRenderingContext2D;
      pen.drawImage(image, 0, 0, size, size);
      return Array.from(pen.getImageData(0, 0, size, size).data);
    },
    { png, size },
  );
  return jsQR(new Uint8ClampedArray(pixels), size, size)?.data ?? "";
}

test("the restaurant's code opens its menu, whatever changes", async ({ browser }) => {
  test.setTimeout(300_000);
  approveEnglish(["Masala Dosa", "Filter Coffee"]);
  menuLanguages("e2e-cafe", ["kn"]);
  realRestaurant("e2e-cafe");
  const owner = await newPerson(browser);
  const team = await newPerson(browser);
  const guest = await newPerson(browser);
  const refused: string[] = [];
  guest.on("console", (m) => {
    if (m.text().includes("Content Security Policy")) refused.push(m.text());
  });

  await fillLogin(owner, APP_ORIGIN, USERS.owner);
  await expectHome(owner, "restaurant");
  await owner.getByRole("link", { name: en["publishing.publish.title"] }).click();
  await owner.getByRole("button", { name: en["publishing.publish.button"], exact: true }).click();
  await expect(owner.getByText(en["publishing.state.live"])).toBeVisible();

  // The Owner downloads the code and prints it.
  await owner.goto(`${APP_ORIGIN}/`);
  await expectHome(owner, "restaurant");
  await owner.getByRole("main").getByRole("link", { name: en["qr.title"], exact: true }).click();
  await expect(owner.getByRole("img", { name: en["qr.alt"] })).toBeVisible();
  await expectAccessible(owner);
  const [download] = await Promise.all([
    owner.waitForEvent("download"),
    owner.getByRole("link", { name: en["qr.download_png"] }).click(),
  ]);
  await guest.goto("about:blank");
  const code = await read(guest, await download.path());
  expect(code).toMatch(new RegExp(`^https://${DOMAIN}:${HTTPS_PORT}/q/[a-z2-7]{12}$`));

  // A diner scans it.
  await guest.goto(code);
  await expect(guest).toHaveURL(CAFE);
  const dosa = guest.getByRole("button", { name: "Masala Dosa", exact: true }).first();
  await expect(dosa).toBeVisible();
  await expect(guest.locator("#plain")).toHaveCount(0);
  // A real restaurant with the setting on may be listed.
  await expect(guest.locator('meta[name="robots"]')).toHaveCount(0);
  await expectAccessible(guest);

  // Kannada, kept by a reload; a dish, left by the phone's Back.
  await guest.getByRole("button", { name: "ಕನ್ನಡ" }).click();
  await expect(guest).toHaveURL(`${CAFE}?lang=kn`);
  await guest.reload();
  await expect(guest.getByRole("heading", { name: KANNADA.menu, exact: true })).toBeVisible();
  await expect(guest.locator("html")).toHaveAttribute("lang", "kn");
  await dosa.click();
  await expect(guest.getByRole("button", { name: KANNADA.back })).toBeVisible();
  await expectAccessible(guest);
  await guest.goBack();
  await expect(guest.getByRole("button", { name: KANNADA.back })).toHaveCount(0);
  await expect(dosa).toBeFocused();
  await expect(guest).toHaveURL(`${CAFE}?lang=kn`);

  // The Owner changes a price and the diner sees it.
  await owner.goto(`${APP_ORIGIN}/`);
  await expectHome(owner, "restaurant");
  await owner.getByRole("link", { name: en["menu.link.quick"] }).click();
  await owner
    .getByRole("button", { name: fill(en["quick.edit_prices_for"], { name: "Filter Coffee" }) })
    .click();
  await owner.getByLabel("Amount in rupees for price 1").fill("35");
  await owner.getByRole("button", { name: en["prices.save"] }).click();
  await expect(owner.getByText(en["save.live"])).toBeVisible();
  await diner(guest, async () => {
    await expect(guest.getByText("₹35", { exact: true })).toBeVisible({ timeout: 3000 });
  });

  // Out of the search engines, at once.
  await owner.goto(`${APP_ORIGIN}/`);
  await expectHome(owner, "restaurant");
  await owner.getByRole("link", { name: en["menu.link.settings"] }).click();
  await owner.getByLabel(en["settings.search.label"]).uncheck();
  await owner.getByRole("button", { name: en["settings.search.save"] }).click();
  await expect(owner.getByText(en["settings.search.saved"])).toBeVisible();
  await diner(guest, async () => {
    await expect(guest.locator('meta[name="robots"]')).toHaveAttribute("content", "noindex", {
      timeout: 3000,
    });
  });
  expect(refused, "nothing on the diner's page breaks its content rules").toEqual([]);

  // Menuly pauses the menu: the same code shows that, and nothing of the menu.
  await loginInternal(team, "admin@example.test");
  await listEveryone(team);
  await team.getByRole("link", { name: "E2E Cafe" }).click();
  await expect(team.getByRole("heading", { level: 1, name: "E2E Cafe" })).toBeVisible();
  await expect(team.getByRole("img", { name: en["qr.alt"] })).toBeVisible();
  await expectAccessible(team);
  await team.getByLabel(en["publishing.standing.reason"]).first().fill("A check of the code.");
  await team.getByRole("button", { name: en["publishing.standing.pause"], exact: true }).click();
  await expect(team.getByText(en["publishing.standing.paused_done"])).toBeVisible();
  await expect(async () => {
    await guest.goto(code);
    await expect(guest.getByText(PAUSED)).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 60_000 });
  await expect(dosa).toHaveCount(0);
  await expectAccessible(guest);

  // The restaurant's address changes: the code still works.
  await team.goto(`${ADMIN_ORIGIN}/`);
  await listEveryone(team);
  await team.getByRole("link", { name: "E2E Cafe" }).click();
  await team.getByLabel(en["admin.slug.new"]).fill("e2e-bistro-two");
  await team.getByRole("button", { name: en["admin.slug.change"] }).click();
  await team
    .getByRole("alertdialog", { name: en["admin.slug.confirm.title"] })
    .getByRole("button", { name: en["admin.slug.confirm.yes"] })
    .click();
  await expect(team.getByText(en["admin.slug.changed"])).toBeVisible();
  await guest.goto(code);
  await expect(guest).toHaveURL(host("e2e-bistro-two"));
  await expect(guest.getByText(PAUSED)).toBeVisible();
});

// A menu that was published, as the diner's phone gets it.
const BISTRO = host("e2e-bistro");

async function readable(page: Page): Promise<void> {
  const plain = page.locator("main.plain");
  await expect.poll(() => plain.evaluate((e) => getComputedStyle(e).opacity)).toBe("1");
  await expect(plain.locator(".plain-name").first()).toBeVisible();
  await expect(plain.locator(".plain-price").first()).toContainText("₹");
  expect(await plain.locator("li").count()).toBe(20);
  await expect(plain.getByRole("link", { name: "Privacy" })).toHaveAttribute(
    "href",
    /\/privacy\/#en$/,
  );
}

test("the menu can be read without the script", async ({ browser, page }) => {
  await bigMenu(page, "e2e-bistro", "ember", 20);
  const context = await browser.newContext({ javaScriptEnabled: false });
  const off = await context.newPage();
  await off.goto(BISTRO);
  await readable(off);
  await context.close();
});

test("the menu can be read when the script never arrives", async ({ page }) => {
  await bigMenu(page, "e2e-bistro", "blossom", 20);
  await page.route("**/assets/*.js", (route) => route.abort());
  await page.goto(BISTRO);
  await readable(page);
  await expectAccessible(page);
});
