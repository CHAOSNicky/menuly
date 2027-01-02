import type { Page } from "@playwright/test";
import { expect } from "./test";

// What a diner sees at the restaurant's address, read again until it holds: a change is there
// within a minute (PB-6).
export async function diner(page: Page, holds: () => Promise<void>): Promise<void> {
  await expect(async () => {
    await page.reload();
    await holds();
  }).toPass({ timeout: 60_000 });
}

// A dish on the public page or a preview of it: the button that opens it.
export const dish = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
