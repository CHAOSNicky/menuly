// Validates the static error pages (static/error-pages), prints the
// Content-Security-Policy each one needs, and checks that the Caddyfile that
// serves them (infra/instance/Caddyfile, D-85 amended by D-95) sends it.
//
// The API's page for a QR code that is not in use follows the same rules; the
// API works out its Content-Security-Policy itself.
//
// Rules: self-contained (no <script>, no external or relative resource
// references, no inline event handlers), noindex, lang set, one section per
// language of D-139, at most 8 KB, exactly one <style> element.
import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const dir = "static/error-pages";
const caddyfile = readFileSync("infra/instance/Caddyfile", "utf8");
const maxBytes = 8 * 1024;
const failures = [];

const pages = readdirSync(dir)
  .filter((f) => f.endsWith(".html"))
  .map((name) => ({ name, path: join(dir, name), servedByCaddy: true }));
pages.push({
  name: "qr/notfound.html",
  path: "services/api/internal/qr/notfound.html",
  servedByCaddy: false,
});

for (const { name, path, servedByCaddy } of pages) {
  const html = readFileSync(path, "utf8");
  const fail = (msg) => failures.push(`${name}: ${msg}`);

  if (Buffer.byteLength(html) > maxBytes) fail(`larger than ${maxBytes} bytes`);
  if (/<script\b/i.test(html)) fail("contains <script>");
  if (/\s(src|href|srcset|action|poster|data)\s*=/i.test(html)) fail("references a resource");
  if (/url\s*\(/i.test(html) || /@import/i.test(html)) fail("CSS references a resource");
  if (/\son[a-z]+\s*=/i.test(html)) fail("contains an inline event handler");
  if (!/<meta name="robots" content="noindex"/.test(html)) fail("missing noindex");
  if (!/<html lang="[a-z]{2}"/.test(html)) fail("missing lang attribute");
  // The pages run no script, so each one says its message in every language.
  for (const lang of ["en", "kn", "hi", "ta"]) {
    if (html.split(`<section lang="${lang}">`).length !== 2) {
      fail(`needs exactly one <section lang="${lang}">`);
    }
  }

  const styles = [...html.matchAll(/<style>([\s\S]*?)<\/style>/g)];
  if (styles.length !== 1) {
    fail("must contain exactly one <style> element");
    continue;
  }
  if (!servedByCaddy) continue;
  const hash = createHash("sha256").update(styles[0][1], "utf8").digest("base64");
  const csp =
    `default-src 'none'; style-src 'sha256-${hash}'; ` +
    `base-uri 'none'; form-action 'none'; frame-ancestors 'none'`;
  console.log(`${name}: Content-Security-Policy: ${csp}`);
  if (!caddyfile.includes(`rewrite * /${name}`)) fail("not served by infra/instance/Caddyfile");
  if (!caddyfile.includes(`Content-Security-Policy "${csp}"`)) {
    fail("infra/instance/Caddyfile does not send this Content-Security-Policy");
  }
}

if (failures.length > 0) {
  console.error(failures.join("\n"));
  process.exit(1);
}
