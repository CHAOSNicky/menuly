// The budgets of the public menu (QR-4): Lighthouse weighs and times the page as a
// mid-range phone on slow 4G gets it, through Caddy, on menus of 150 and 300 dishes with
// pictures, in both designs. A budget that fails fails the run. Each run writes its
// figures to budget-results/.
import { X509Certificate, createHash } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { chromium } from "@playwright/test";
import lighthouse from "lighthouse";
import { bigMenu } from "../lib/bigMenu";
import { DOMAIN, HTTPS_PORT } from "../lib/env";
import { expect, test } from "../lib/test";

const SLUG = "e2e-bistro";
const ADDRESS = `https://${SLUG}.${DOMAIN}:${HTTPS_PORT}/`;
const PORT = Number(process.env["E2E_LIGHTHOUSE_PORT"] ?? "9477"); // not 9333, which the object storage uses
const results = path.join(import.meta.dirname, "..", "budget-results");

const KB = 1024;
const LCP_MS = 2500;
const SCRIPT = 120 * KB;
const IMAGES = 100 * KB;
const answerBudget = { 150: 60 * KB, 300: 120 * KB };
const totalBudget = { 150: 300 * KB, 300: 360 * KB };

interface Weighed {
  lcp: number;
  total: number;
  script: number;
  images: number;
  answer: number;
  answers: number;
  font: number;
  largestElement: string;
}

// The certificates of this run's local authority, which the measuring browser accepts
// and no others.
function trusted(): string {
  const dir = process.env["E2E_CADDY_CERTS"];
  if (!dir) throw new Error("E2E_CADDY_CERTS is not set: global setup did not run");
  return ["root.crt", "intermediate.crt"]
    .map((file) => {
      const key = new X509Certificate(readFileSync(path.join(dir, file))).publicKey;
      return createHash("sha256")
        .update(key.export({ type: "spki", format: "der" }))
        .digest("base64");
    })
    .join(",");
}

async function weigh(url: string): Promise<Weighed> {
  const profile = mkdtempSync(path.join(tmpdir(), "menuly-budget-"));
  const executablePath = process.env["PLAYWRIGHT_CHROMIUM_EXECUTABLE"];
  const browser = await chromium.launchPersistentContext(profile, {
    args: [`--remote-debugging-port=${PORT}`, `--ignore-certificate-errors-spki-list=${trusted()}`],
    // The full browser, also headless: what Lighthouse is made for.
    ...(executablePath ? { executablePath } : { channel: "chromium" }),
  });
  try {
    const run = await lighthouse(url, {
      port: PORT,
      onlyCategories: ["performance"],
      // Its picture of the whole page would stretch the screen over the menu and load
      // pictures no diner has asked for.
      disableFullPageScreenshot: true,
      logLevel: "silent",
    });
    const { lhr } = must(run, "the Lighthouse run");
    const audits = lhr.audits;
    expect(lhr.runtimeError, "Lighthouse ran").toBeUndefined();
    const items = (
      must(audits["network-requests"], "the requests").details as unknown as {
        items: { url: string; resourceType?: string; transferSize: number }[];
      }
    ).items;
    const sum = (kind?: string) =>
      items
        .filter((i) => kind === undefined || i.resourceType === kind)
        .reduce((total, i) => total + i.transferSize, 0);
    const answers = items.filter((i) => i.url.includes("/api/public/menus/"));
    const lcp = must(audits["largest-contentful-paint"]?.numericValue, "the LCP");
    const insight = JSON.stringify(audits["lcp-breakdown-insight"]?.details ?? "");
    return {
      lcp: Math.round(lcp),
      total: sum(),
      script: sum("Script"),
      images: sum("Image"),
      font: sum("Font"),
      answer: answers.reduce((total, i) => total + i.transferSize, 0),
      answers: answers.length,
      largestElement: /"selector":"([^"]+)"/.exec(insight)?.[1] ?? "",
    };
  } finally {
    await browser.close();
    rmSync(profile, { recursive: true, force: true });
  }
}

function must<T>(value: T | null | undefined, what: string): T {
  if (value === null || value === undefined) throw new Error(`${what} is missing`);
  return value;
}

const median = (values: number[]) =>
  must([...values].sort((a, b) => a - b)[Math.floor(values.length / 2)], "a run");

for (const design of ["ember", "blossom"] as const) {
  for (const dishes of [150, 300] as const) {
    test(`the ${design} menu of ${dishes} dishes is within its budgets`, async ({ page }, info) => {
      test.skip(info.project.name !== "chromium-mobile", "weighed once, in Chromium as a phone");
      test.setTimeout(600_000);
      await bigMenu(page, SLUG, design, dishes);

      const runs: Weighed[] = [];
      for (let i = 0; i < 3; i++) runs.push(await weigh(ADDRESS));
      const figure = (key: Exclude<keyof Weighed, "largestElement">) =>
        median(runs.map((r) => r[key]));
      const english = {
        lcp: figure("lcp"),
        total: figure("total"),
        script: figure("script"),
        images: figure("images"),
        font: figure("font"),
        answer: figure("answer"),
        answers: figure("answers"),
        largestElement: must(runs[0], "a run").largestElement,
      };
      const others: Record<string, Weighed> = {};
      for (const lang of ["kn", "hi", "ta"]) others[lang] = await weigh(`${ADDRESS}?lang=${lang}`);

      const summary = { design, dishes, english, runs, others };
      mkdirSync(results, { recursive: true });
      writeFileSync(
        path.join(results, `menu-${design}-${dishes}.json`),
        `${JSON.stringify(summary, null, 2)}\n`,
      );
      const line = (lang: string, w: Weighed) =>
        `${design} ${dishes} ${lang}: LCP ${w.lcp} ms, total ${Math.round(w.total / KB)} KB, script ` +
        `${Math.round(w.script / KB)} KB, answer ${Math.round(w.answer / KB)} KB, pictures ` +
        `${Math.round(w.images / KB)} KB, fonts ${Math.round(w.font / KB)} KB`;
      console.log(
        [line("en", english), ...Object.entries(others).map(([l, w]) => line(l, w))].join("\n"),
      );

      expect.soft(english.answers, "the app uses the answer the page preloaded").toBe(1);
      expect.soft(english.lcp, "largest contentful paint").toBeLessThanOrEqual(LCP_MS);
      expect.soft(english.script, "script").toBeLessThanOrEqual(SCRIPT);
      expect.soft(english.images, "first pictures").toBeLessThanOrEqual(IMAGES);
      // QR-4 measures the answer in English and in English plus one language, and holds
      // the page to its weight in every language.
      for (const [lang, w] of [["en", english], ...Object.entries(others)] as const) {
        expect.soft(w.answer, `the answer (${lang})`).toBeLessThanOrEqual(answerBudget[dishes]);
        expect.soft(w.total, `everything (${lang})`).toBeLessThanOrEqual(totalBudget[dishes]);
      }
    });
  }
}
