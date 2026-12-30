import type { Browser, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { expectAccessible } from "../lib/a11y";
import { tickAt } from "../lib/clock";
import { approveEnglish, inOnboarding } from "../lib/db";
import { APP_ORIGIN, DOMAIN, HTTPS_PORT, USERS } from "../lib/env";
import { clearMail, subjectsFor, waitForMail } from "../lib/mail";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin, listEveryone, loginInternal, sendMenu } from "../lib/ui";

const ADMIN = "admin@example.test";
const CAFE = `https://e2e-cafe.${DOMAIN}:${HTTPS_PORT}/`;
const BISTRO = `https://e2e-bistro.${DOMAIN}:${HTTPS_PORT}/`;

// The public page's words (apps/public-menu/src/strings.ts, whose types this project cannot
// load).
const PAUSED = "This menu is not available right now.";
const NOT_FOUND = "There is no menu at this address.";

const fill = (text: string, values: Record<string, string>) =>
  text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");

// The words of a message around its values, such as a date the journey does not work out.
const around = (text: string) =>
  new RegExp(text.replace(/[.*+?^$()|[\]\\]/g, "\\$&").replace(/\{\w+\}/g, ".+"));

// A date and time in India time, as a datetime-local value or an ISO date.
const india = (at: Date) => new Date(at.getTime() + 5.5 * 3_600_000).toISOString().slice(0, 16);
const indiaDay = (daysAhead: number) =>
  india(new Date(Date.now() + daysAhead * 86_400_000)).slice(0, 10);

// The clock writes reminders from 10:00 India time: that hour today, or now when later.
const reminderTime = () => new Date(Math.max(Date.now(), Date.parse(`${indiaDay(0)}T10:00+05:30`)));

// Each person has a browser of their own, as they would.
async function newPerson(browser: Browser): Promise<Page> {
  const context = await browser.newContext();
  return context.newPage();
}

// What a diner sees at the restaurant's address, read again until it holds: a change is there
// within a minute (PB-6).
async function diner(page: Page, holds: () => Promise<void>): Promise<void> {
  await expect(async () => {
    await page.reload();
    await holds();
  }).toPass({ timeout: 60_000 });
}

// A dish on the public page or a preview of it: the button that opens it.
const dish = (page: Page, name: string) => page.getByRole("button", { name, exact: true });

async function dinerSeesMenu(page: Page, name: string, price: string): Promise<void> {
  await diner(page, async () => {
    await expect(dish(page, name)).toBeVisible({ timeout: 3000 });
    await expect(page.getByText(price, { exact: true })).toBeVisible({ timeout: 1000 });
  });
}

async function dinerSeesPaused(page: Page): Promise<void> {
  await diner(page, async () => {
    await expect(page.getByText(PAUSED)).toBeVisible({ timeout: 3000 });
  });
  await expect(dish(page, "Masala Dosa")).toHaveCount(0);
}

// E2E Cafe's page in the admin dashboard.
async function teamRestaurant(page: Page): Promise<void> {
  await listEveryone(page);
  await page.getByRole("link", { name: "E2E Cafe" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "E2E Cafe" })).toBeVisible();
}

async function ownerHome(page: Page): Promise<void> {
  await page.goto(`${APP_ORIGIN}/`);
  await expectHome(page, "restaurant");
}

async function openDish(page: Page, name: string): Promise<void> {
  await ownerHome(page);
  await page.getByRole("link", { name: en["menu.link.edit"] }).click();
  await page.getByRole("link", { name, exact: true }).click();
  await expect(page.getByRole("heading", { name: en["item.title_edit"] })).toBeVisible();
}

test("publishing: approve, change, go back, pause and resume", async ({ browser }) => {
  test.setTimeout(300_000);
  inOnboarding("e2e-cafe", []);
  const team = await newPerson(browser);
  const owner = await newPerson(browser);
  const staff = await newPerson(browser);
  const guest = await newPerson(browser);

  // Menuly sends the prepared menu; the Owner approves it, which puts it live.
  await loginInternal(team, ADMIN);
  await sendMenu(team);
  await guest.goto(CAFE);
  await expect(guest.getByText(NOT_FOUND)).toBeVisible();
  await fillLogin(owner, APP_ORIGIN, USERS.owner);
  await expectHome(owner, "restaurant");
  await owner.getByRole("link", { name: en["dietary.approval_waiting"] }).click();
  for (const name of ["Masala Dosa", "Filter Coffee"]) {
    await owner.getByLabel(fill(en["menu_approval.tick"], { name })).check();
  }
  await expectAccessible(owner);
  await owner.getByRole("button", { name: en["menu_approval.approve"] }).click();
  await expect(owner.getByText(en["menu_approval.approved"])).toBeVisible();
  await expect(owner.getByText(en["publishing.state.live"])).toBeVisible();
  await expectAccessible(owner);
  await dinerSeesMenu(guest, "Filter Coffee", "₹30");
  // Seen now, so that its absence after the hide says something.
  await expect(dish(guest, "Chef's Special")).toBeVisible();
  await expectAccessible(guest);

  // The start page says where the menu and the trial stand.
  await ownerHome(owner);
  await expect(owner.getByText(en["publishing.state.live"])).toBeVisible();
  await expect(owner.getByText(around(en["publishing.trial.ends"]))).toBeVisible();
  await expectAccessible(owner);

  // The Owner renames a dish and Staff change its price: both reach the open address.
  await openDish(owner, "Filter Coffee");
  await owner.getByLabel(en["item.name"], { exact: true }).fill("Degree Coffee");
  await owner.getByRole("button", { name: en["item.save"], exact: true }).click();
  await expect(owner.getByText(en["save.live"])).toBeVisible();
  // Timed from the Owner's own Save.
  await dinerSeesMenu(guest, "Degree Coffee", "₹30");

  await fillLogin(staff, APP_ORIGIN, USERS.staff);
  await expectHome(staff, "restaurant");
  await staff.getByRole("link", { name: en["menu.link.quick"] }).click();
  await staff
    .getByRole("button", { name: fill(en["quick.edit_prices_for"], { name: "Degree Coffee" }) })
    .click();
  await staff.getByLabel("Amount in rupees for price 1").fill("35");
  await staff.getByRole("button", { name: en["prices.save"] }).click();
  await expect(staff.getByText(en["save.live"])).toBeVisible();
  await dinerSeesMenu(guest, "Degree Coffee", "₹35");

  // Menuly hides a dish, which needs no request of the restaurant.
  await teamRestaurant(team);
  await team.getByRole("link", { name: en["menu.link.quick"] }).click();
  await team
    .getByRole("button", { name: fill(en["menu.category.hide"], { name: "Chef's Special" }) })
    .click();
  await expect(
    team.getByRole("button", { name: fill(en["menu.category.show"], { name: "Chef's Special" }) }),
  ).toBeVisible();
  await diner(guest, async () => {
    await expect(dish(guest, "Masala Dosa")).toBeVisible({ timeout: 3000 });
    await expect(dish(guest, "Chef's Special")).toHaveCount(0, { timeout: 1000 });
  });

  // The menu goes back to version 1 on the restaurant's recorded request.
  await teamRestaurant(team);
  await team
    .getByRole("button", { name: fill(en["publishing.versions.see_version"], { n: "1" }) })
    .click();
  await expect(dish(team, "Filter Coffee")).toBeVisible();
  await expectAccessible(team);
  await team
    .getByRole("button", { name: fill(en["publishing.versions.go_back_version"], { n: "1" }) })
    .click();
  const question = team.getByRole("alertdialog");
  await question.getByLabel(en["change_request.asked_by"]).fill("Test Owner");
  await question.getByLabel(en["change_request.when"]).fill(india(new Date()));
  await question.getByLabel(en["change_request.note"]).fill("Asked to have the old menu back.");
  await question.getByRole("button", { name: en["change_request.record"] }).click();
  const goBack = question.getByRole("button", {
    name: en["publishing.versions.confirm"],
    exact: true,
  });
  await expect(goBack).toBeEnabled();
  await expectAccessible(team);
  const asked = Date.now();
  await goBack.click();
  await expect(team.getByText(en["publishing.versions.done"])).toBeVisible();
  await expectAccessible(team);

  // The old name is back; today's price and the hidden dish stay (D-197, PB-5).
  await dinerSeesMenu(guest, "Filter Coffee", "₹35");
  expect(Date.now() - asked, "going back takes under 5 minutes").toBeLessThan(300_000);
  await expect(dish(guest, "Chef's Special")).toHaveCount(0);
  await ownerHome(owner);
  await owner.getByRole("link", { name: en["menu.link.edit"] }).click();
  await expect(owner.getByRole("link", { name: "Filter Coffee", exact: true })).toBeVisible();

  // Menuly pauses the menu: diners see the paused page and the Owner is told.
  await teamRestaurant(team);
  await clearMail();
  await team.getByLabel(en["publishing.standing.reason"]).first().fill("A check of the menu.");
  await team.getByRole("button", { name: en["publishing.standing.pause"], exact: true }).click();
  await expect(team.getByText(en["publishing.standing.paused_done"])).toBeVisible();
  await expectAccessible(team);
  expect((await waitForMail(USERS.owner)).subject).toBe("Menuly has paused your menu");
  await dinerSeesPaused(guest);
  await expectAccessible(guest);
  await ownerHome(owner);
  await expect(owner.getByText(en["publishing.state.paused_menuly_change"])).toBeVisible();
  await expectAccessible(owner);

  await clearMail();
  await team.getByRole("button", { name: en["publishing.standing.resume"] }).click();
  await expect(team.getByText(en["publishing.standing.resumed_done"])).toBeVisible();
  await expectAccessible(team);
  expect((await waitForMail(USERS.owner)).subject).toBe("Your menu is online again");
  await dinerSeesMenu(guest, "Filter Coffee", "₹35");
});

test("publishing: an Owner publishes, and the trial ends and is paid", async ({ browser }) => {
  test.setTimeout(300_000);
  approveEnglish(["Masala Dosa", "Filter Coffee"]);
  const team = await newPerson(browser);
  const owner = await newPerson(browser);
  const guest = await newPerson(browser);

  // Nothing is at an address before its restaurant publishes.
  await guest.goto(BISTRO);
  await expect(guest.getByText(NOT_FOUND)).toBeVisible();
  await expectAccessible(guest);

  await fillLogin(owner, APP_ORIGIN, USERS.owner);
  await expectHome(owner, "restaurant");
  await expect(owner.getByText(en["publishing.state.not_published"])).toBeVisible();
  await expectAccessible(owner);
  await owner.getByRole("link", { name: en["publishing.publish.title"] }).click();
  await expect(
    owner.getByRole("heading", { name: fill(en["publishing.publish.left_out"], { n: "1" }) }),
  ).toBeVisible();
  const publish = owner.getByRole("button", { name: en["publishing.publish.button"], exact: true });
  await expect(publish).toBeEnabled();
  await expectAccessible(owner);
  await publish.click();
  await expect(owner.getByText(en["publishing.state.live"])).toBeVisible();
  // The focus is on where the menu stands, not lost with the button.
  await expect(owner.locator(":focus")).toContainText(en["publishing.state.live"]);
  await expectAccessible(owner);
  await guest.goto(CAFE);
  await dinerSeesMenu(guest, "Filter Coffee", "₹30");
  await expect(dish(guest, "Chef's Special")).toHaveCount(0);
  await expectAccessible(guest);

  // Menuly moves the end of this test restaurant's trial to tomorrow night.
  await loginInternal(team, ADMIN);
  await teamRestaurant(team);
  // Recording that a restaurant left asks first; this one stays.
  const left = team.getByRole("region", { name: en["publishing.standing.churn_title"] });
  await left.getByLabel(en["publishing.standing.reason"]).fill("A check of the question.");
  await left.getByRole("button", { name: en["publishing.standing.churn"] }).click();
  await expect(left.getByRole("alertdialog")).toBeVisible();
  await expectAccessible(team);
  await left.getByRole("button", { name: en["actions.cancel"] }).click();
  await expect(left.getByRole("alertdialog")).toHaveCount(0);
  const trialEnd = team.getByLabel(en["publishing.standing.trial_label"]);
  const move = team.getByRole("button", { name: en["publishing.standing.trial_move"] });
  await clearMail();
  await trialEnd.fill(`${indiaDay(1)}T23:00`);
  await move.click();
  await expect(team.getByText(en["publishing.standing.trial_moved"])).toBeVisible();
  tickAt(reminderTime());
  expect((await waitForMail(USERS.owner)).subject).toMatch(/^Your menu pauses on /);
  await ownerHome(owner);
  await expect(owner.getByText(around(en["publishing.trial.ends"]))).toBeVisible();
  await expectAccessible(owner);

  // The trial ends within two minutes, and the clock pauses the menu.
  const end = new Date(Math.ceil((Date.now() + 20_000) / 60_000) * 60_000);
  await trialEnd.fill(india(end));
  await move.click();
  // Before the end: the worker's own tick may send the email of the pause first.
  await clearMail();
  await expect.poll(() => Date.now(), { timeout: 100_000 }).toBeGreaterThan(end.getTime());
  tickAt(reminderTime());
  await expect.poll(() => subjectsFor(USERS.owner)).toContain("Your menu is paused");
  await dinerSeesPaused(guest);

  // The Owner can still read the dashboard, and change nothing.
  await ownerHome(owner);
  await expect(owner.getByText(en["restaurant.read_only"])).toBeVisible();
  await expect(owner.getByText(around(en["publishing.trial.access_ends"]))).toBeVisible();
  await expectAccessible(owner);

  // Menuly records a date paid until, and the menu is back.
  await teamRestaurant(team);
  await team.getByLabel(en["publishing.standing.paid_label"]).fill(indiaDay(30));
  await team.getByRole("button", { name: en["publishing.standing.record"] }).click();
  const question = team.getByRole("alertdialog");
  await expect(question).toBeVisible();
  await expectAccessible(team);
  await question.getByRole("button", { name: en["publishing.standing.confirm"] }).click();
  await expect(team.getByText(en["publishing.standing.recorded"])).toBeVisible();
  await expectAccessible(team);
  await dinerSeesMenu(guest, "Filter Coffee", "₹30");
  await ownerHome(owner);
  await expect(owner.getByText(en["publishing.state.live"])).toBeVisible();
  await expect(owner.getByText(around(en["publishing.trial.paid"]))).toBeVisible();
  await expect(owner.getByText(en["restaurant.read_only"])).toHaveCount(0);
  await expectAccessible(owner);
});
