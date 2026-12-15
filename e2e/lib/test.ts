import { test as base } from "@playwright/test";
import { clearMail } from "./mail";
import { resetState } from "./db";

// Every journey starts from the seeded database and an empty mailbox.
export const test = base.extend<{ seeded: true }>({
  seeded: [
    // eslint-disable-next-line no-empty-pattern -- Playwright requires a destructured first argument
    async ({}, use) => {
      resetState();
      await clearMail();
      await use(true);
    },
    { auto: true },
  ],
});

export { expect } from "@playwright/test";
