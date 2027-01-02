import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { OwnerApi } from "../lib/api";
import { menuLanguages, setUILocale } from "../lib/db";
import { ADMIN_ORIGIN, APP_ORIGIN, FAKE_SARVAM, USERS } from "../lib/env";
import { fits, inEveryLanguage, LOCALES, STRINGS } from "../lib/languages";
import { expect, test } from "../lib/test";
import { tokenLink, waitForMail } from "../lib/mail";
import { drawnJpeg, jpegFile } from "../lib/pictures";
import { expectHome, fillLogin, listEveryone, loginInternal } from "../lib/ui";

const ADMIN = "admin@example.test";

test.use({ viewport: { width: 360, height: 740 } });
test.describe.configure({ timeout: 240_000 });

test("languages-layout: the restaurant dashboard", async ({ page }) => {
  await page.goto(`${APP_ORIGIN}/login`);
  for (const locale of LOCALES) {
    await page.getByRole("combobox").selectOption(locale);
    await fits(page, locale, "login");
  }
  // The other screens of a visitor: asking for a new password, and an invitation,
  // which opens in the language of its link.
  for (const locale of LOCALES) {
    await page.goto(`${APP_ORIGIN}/reset`);
    await page.getByRole("combobox").selectOption(locale);
    await fits(page, locale, "reset");
    const owner = await OwnerApi.login(USERS.owner);
    const email = `e2e-layout-${locale}@example.test`;
    try {
      await owner.invite(email, "E2E Layout", "staff", locale);
    } finally {
      await owner.dispose();
    }
    await page.goto(tokenLink((await waitForMail(email)).text, "invite"));
    await fits(page, locale, "invite");
  }
  await page.goto(`${APP_ORIGIN}/login`);
  await page.getByRole("combobox").selectOption("en");
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  const home = page.url();

  await page.goto(`${home}/menu`);
  const dish = page.locator('a[href*="/menu/items/"]:not([href$="/new"])').first();
  const item = await dish.getAttribute("href");
  expect(item).toBeTruthy();

  for (const [screen, url] of [
    ["home", home],
    ["members", `${home}/members`],
    ["menu", `${home}/menu`],
    ["item", `${APP_ORIGIN}${item}`],
    ["languages", `${home}/languages`],
    ["reviews", `${home}/reviews`],
    ["account", `${APP_ORIGIN}/account`],
  ] as const) {
    await inEveryLanguage(page, USERS.owner, screen, url);
  }

  // The Photos page with two picked files, so that their rows and the tick are on it.
  setUILocale(USERS.owner, "en");
  const files = [
    jpegFile("IMG_20260101_123456789_masala_dosa.jpg", await drawnJpeg(page, "Dosa")),
    jpegFile("coffee.jpg", await drawnJpeg(page, "Coffee")),
  ];
  await inEveryLanguage(page, USERS.owner, "photos", `${home}/photos`, async (strings) => {
    const chooser = page.waitForEvent("filechooser");
    await page.getByRole("button", { name: strings["photo.page.add"] }).click();
    await (await chooser).setFiles(files);
    const progress = strings["photo.page.progress"].replace("{ready}", "2").replace("{total}", "2");
    await expect(page.getByText(progress)).toBeVisible();
  });
});

// A made-up printed page.
async function photo(page: Page, heading: string): Promise<Buffer> {
  const printed = await page.context().newPage();
  await printed.setContent(
    `<body style="font:32px sans-serif;width:600px;height:800px"><h1>${heading}</h1></body>`,
  );
  const picture = await printed.screenshot({ type: "jpeg" });
  await printed.close();
  return picture;
}

test("languages-layout: the restaurant's own menu upload", async ({ page }) => {
  await fetch(`${FAKE_SARVAM}/control`);
  menuLanguages("e2e-cafe", ["kn"]);
  await fillLogin(page, APP_ORIGIN, USERS.owner);
  await expectHome(page, "restaurant");
  const home = page.url();
  const files = [
    { name: "page-1.jpg", mimeType: "image/jpeg", buffer: await photo(page, "Dosas") },
  ];
  await inEveryLanguage(page, USERS.owner, "own-upload", `${home}/import`, async (strings) => {
    await page.getByLabel(strings["menuImport.files"]).setInputFiles(files);
    await expect(page.getByRole("button", { name: strings["menuImport.start"] })).toBeEnabled();
  });

  setUILocale(USERS.owner, "en");
  await page.goto(`${home}/import`);
  await page.getByLabel(en["menuImport.files"]).setInputFiles(files);
  await page.getByRole("button", { name: en["menuImport.start"] }).click();
  const row = (name: string) => page.getByRole("button", { name: new RegExp(`^${name}`) });
  const accept = page.getByRole("button", { name: en["menuImport.accept"], exact: true });
  await expect(row("Dosas")).toHaveAttribute("aria-expanded", "true");
  const check = page.url();
  await accept.click();
  await expect(row("Masala Dosa")).toHaveAttribute("aria-expanded", "true");

  // A dish open with its diet and allergen fields.
  await inEveryLanguage(page, USERS.owner, "own-check", check, async () => {
    await expect(row("Masala Dosa")).toHaveAttribute("aria-expanded", "true");
  });

  // The menu as diners will see it, a row that stays out, and the tick.
  setUILocale(USERS.owner, "en");
  await page.goto(check);
  await page.getByLabel(en["item.dietary"]).selectOption("veg");
  await accept.click();
  await expect(row("Set Dosa")).toHaveAttribute("aria-expanded", "true");
  await inEveryLanguage(page, USERS.owner, "own-publish", `${check}/publish`, async (strings) => {
    await expect(page.getByLabel(strings["dietary.tick"])).toBeVisible();
  });

  await inEveryLanguage(
    page,
    USERS.owner,
    "own-translations",
    `${home}/translations/kn`,
    async (strings) => {
      await expect(
        page.getByRole("heading", { level: 1, name: strings["translation.title"] }),
      ).toBeVisible();
    },
  );
});

test("languages-layout: the admin dashboard and the menu reader", async ({ page }) => {
  // The provider stand-in starts from its first page, whatever ran before.
  await fetch(`${FAKE_SARVAM}/control`);
  await loginInternal(page, ADMIN);
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await expect(page.getByRole("link", { name: en["menuImport.link"] })).toBeVisible();
  const restaurant = page.url();

  for (const [screen, url] of [
    ["admin-restaurants", `${ADMIN_ORIGIN}/restaurants`],
    ["admin-restaurant", restaurant],
    ["admin-review-queue", `${ADMIN_ORIGIN}/reviews`],
  ] as const) {
    await inEveryLanguage(page, ADMIN, screen, url);
  }
  // The new restaurant form with its Owner, who is invited in a picked language.
  await inEveryLanguage(
    page,
    ADMIN,
    "admin-new-restaurant",
    `${ADMIN_ORIGIN}/restaurants/new`,
    async (strings) => {
      await page.getByLabel(strings["admin.create.owner_toggle"]).check();
      await expect(page.getByLabel(strings["members.invite.language"])).toBeVisible();
    },
  );

  // The upload page, with a refused file and the estimate of an accepted one.
  setUILocale(ADMIN, "en");
  await page.goto(`${restaurant}/import`);
  const files = [
    { name: "page-1.jpg", mimeType: "image/jpeg", buffer: await photo(page, "Dosas") },
    { name: "IMG_0001.HEIC", mimeType: "image/heic", buffer: Buffer.from("x") },
  ];
  for (const locale of LOCALES) {
    const strings = STRINGS[locale];
    setUILocale(ADMIN, locale);
    await page.goto(`${restaurant}/import`);
    await page.getByLabel(strings["menuImport.files"]).setInputFiles(files);
    await expect(page.getByRole("listitem").filter({ hasText: "IMG_0001.HEIC" })).toContainText(
      strings["menuImport.error.heic_not_supported"],
    );
    await expect(page.getByRole("button", { name: strings["menuImport.start"] })).toBeEnabled();
    await fits(page, locale, "import-upload");
  }

  setUILocale(ADMIN, "en");
  await page.goto(`${restaurant}/import`);
  await page.getByLabel(en["menuImport.files"]).setInputFiles(files.slice(0, 1));
  await page.getByRole("checkbox", { name: en["language.name.kn"] }).check();
  await page.getByRole("button", { name: en["menuImport.start"] }).click();
  const row = (name: string) => page.getByRole("button", { name: new RegExp(`^${name}`) });
  await expect(row("Masala Dosa")).toBeVisible();
  const check = page.url();

  // One dish open, with all its fields and its part of the printed page.
  await inEveryLanguage(page, ADMIN, "import-check", check, async () => {
    await row("Masala Dosa").click();
    await expect(row("Masala Dosa")).toHaveAttribute("aria-expanded", "true");
  });

  // The list of earlier uploads.
  await inEveryLanguage(page, ADMIN, "import-earlier", `${restaurant}/import`, async (strings) => {
    await expect(page.getByRole("heading", { name: strings["menuImport.earlier"] })).toBeVisible();
  });

  // Every row accepted, then translated: the second check and the panel that adds the dishes.
  setUILocale(ADMIN, "en");
  await page.goto(check);
  const accept = page.getByRole("button", { name: en["menuImport.accept"], exact: true });
  // Each accept opens the next row that still waits; `done` rows are checked already.
  const acceptAll = async (names: string[], done: number) => {
    await row("Dosas").click();
    for (const [i, name] of names.entries()) {
      await expect(row(name)).toHaveAttribute("aria-expanded", "true");
      await accept.click();
      const progress = en["menuImport.progress"]
        .replace("{done}", String(done + i + 1))
        .replace("{total}", "3");
      await expect(page.getByText(progress)).toBeVisible();
    }
  };
  const translate = page.getByRole("button", {
    name: new RegExp(en["menuImport.translate"].split("{")[0] ?? ""),
  });
  await acceptAll(["Dosas", "Masala Dosa", "Set Dosa"], 0);
  await translate.click();
  await expect(
    page.getByRole("heading", { level: 1, name: en["menuImport.step_translations"] }),
  ).toBeVisible();
  await inEveryLanguage(page, ADMIN, "import-translations", check, async () => {
    await row("Dosas").click();
    await expect(row("Dosas")).toHaveAttribute("aria-expanded", "true");
  });
  setUILocale(ADMIN, "en");
  await page.goto(check);
  // Masala Dosa keeps its printed Kannada name, so only the other two wait.
  await acceptAll(["Dosas", "Set Dosa"], 1);
  await inEveryLanguage(page, ADMIN, "import-add", check, async (strings) => {
    await expect(page.getByRole("button", { name: strings["menuImport.add.title"] })).toBeVisible();
  });
});

test("languages-layout: the team page", async ({ page }) => {
  await loginInternal(page, USERS.platformOwner);
  await inEveryLanguage(page, USERS.platformOwner, "admin-team", `${ADMIN_ORIGIN}/team`);
});
