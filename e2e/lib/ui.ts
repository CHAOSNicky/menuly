import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { SEED_PASSWORD } from "./env";

// Fills and submits the login form of a dashboard (English).
export async function fillLogin(
  page: Page,
  origin: string,
  email: string,
  password = SEED_PASSWORD,
): Promise<void> {
  await page.goto(`${origin}/login`);
  await page.getByLabel(en["auth.email.label"]).fill(email);
  await page.getByLabel(en["auth.password.label"]).fill(password);
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
}

export async function expectHome(page: Page, app: "restaurant" | "admin"): Promise<void> {
  await expect(
    page.getByRole("heading", {
      name: en[app === "admin" ? "home.admin.title" : "home.restaurant.title"],
    }),
  ).toBeVisible();
}

export async function logout(page: Page): Promise<void> {
  await page.getByRole("button", { name: en["auth.logout"] }).click();
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
}
