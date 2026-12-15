import AxeBuilder from "@axe-core/playwright";
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

// No violation of WCAG 2.0 and 2.1 level A and AA on the screen as it is now.
export async function expectAccessible(page: Page): Promise<void> {
  // Let finite transitions end first: a button fading back from its disabled
  // opacity would otherwise be measured half-transparent (color-contrast).
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every((a) => a.playState !== "running" || a.effect?.getTiming().iterations === Infinity),
  );
  const result = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  const summary = result.violations.map(
    (v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(" | ")}`,
  );
  expect(summary, `axe violations on ${page.url()}`).toEqual([]);
}
