// Validates the static error pages (static/error-pages) and the main site
// (static/site), prints the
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
import { existsSync, readdirSync, readFileSync } from "node:fs";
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

// The main site (static/site) says everything in every language on one page, as
// files of its own origin only: its Content-Security-Policy allows no inline
// style and no script.
const site = "static/site";
for (const name of ["index.html", "privacy/index.html", "404.html"]) {
  const fail = (msg) => failures.push(`site ${name}: ${msg}`);
  let html;
  try {
    html = readFileSync(join(site, name), "utf8");
  } catch {
    fail("missing");
    continue;
  }
  if (/<script\b/i.test(html)) fail("contains <script>");
  if (/<style\b|\sstyle\s*=|\son[a-z]+\s*=/i.test(html))
    fail("contains an inline style or handler");
  if (!/<html lang="en">/.test(html)) fail('missing <html lang="en">');
  for (const [, , target] of html.matchAll(/\s(src|href|srcset|action|poster|data)="([^"]*)"/g)) {
    if (!/^(\/(?!\/)|#|mailto:)/.test(target)) fail(`refers outside the site: ${target}`);
    else if (/\.(css|svg|ico|png)$/.test(target) && !existsSync(join(site, target))) {
      fail(`refers to a missing file: ${target}`);
    }
  }
  const counts = ["en", "kn", "hi", "ta"].map((lang) => {
    const parts = html.split(`<section lang="${lang}" id="${lang}">`);
    if (parts.length !== 2) fail(`needs exactly one <section lang="${lang}" id="${lang}">`);
    const section = parts[1]?.split("</section>")[0] ?? "";
    if ([...section.matchAll(/<h1\b/g)].length !== 1) fail(`needs one <h1> in ${lang}`);
    return [...section.matchAll(/<(h1|h2|p|li)\b/g)].length;
  });
  if (new Set(counts).size !== 1) fail(`the languages say different numbers of texts: ${counts}`);
  if (name === "404.html" && !/<meta name="robots" content="noindex"/.test(html)) {
    fail("missing noindex");
  }
}
if (!/handle_errors 404 \{[^}]*rewrite \* \/404\.html/.test(caddyfile)) {
  failures.push("infra/instance/Caddyfile does not serve the main site's 404 page");
}

if (failures.length > 0) {
  console.error(failures.join("\n"));
  process.exit(1);
}
