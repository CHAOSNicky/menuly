// Validates the static error pages (static/error-pages) and prints the
// Content-Security-Policy each one needs, for the CloudFront response headers
// policy that serves them (T3).
//
// Rules: self-contained (no <script>, no external or relative resource
// references, no inline event handlers), noindex, lang set, at most 8 KB,
// exactly one <style> element.
import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const dir = "static/error-pages";
const maxBytes = 8 * 1024;
const failures = [];

for (const name of readdirSync(dir).filter((f) => f.endsWith(".html"))) {
  const html = readFileSync(join(dir, name), "utf8");
  const fail = (msg) => failures.push(`${name}: ${msg}`);

  if (Buffer.byteLength(html) > maxBytes) fail(`larger than ${maxBytes} bytes`);
  if (/<script\b/i.test(html)) fail("contains <script>");
  if (/\s(src|href|srcset|action|poster|data)\s*=/i.test(html)) fail("references a resource");
  if (/url\s*\(/i.test(html) || /@import/i.test(html)) fail("CSS references a resource");
  if (/\son[a-z]+\s*=/i.test(html)) fail("contains an inline event handler");
  if (!/<meta name="robots" content="noindex"/.test(html)) fail("missing noindex");
  if (!/<html lang="[a-z]{2}"/.test(html)) fail("missing lang attribute");

  const styles = [...html.matchAll(/<style>([\s\S]*?)<\/style>/g)];
  if (styles.length !== 1) {
    fail("must contain exactly one <style> element");
    continue;
  }
  const hash = createHash("sha256").update(styles[0][1], "utf8").digest("base64");
  console.log(
    `${name}: Content-Security-Policy: default-src 'none'; style-src 'sha256-${hash}'; ` +
      `base-uri 'none'; form-action 'none'; frame-ancestors 'none'`,
  );
}

if (failures.length > 0) {
  console.error(failures.join("\n"));
  process.exit(1);
}
