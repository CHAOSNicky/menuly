// Writes texts-for-review.csv for the native speakers (D-139): every screen text,
// email, public page and error page, with the four languages side by side. The file is
// not committed; `make texts-list` makes it again from the code.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { basename, join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

const languages = ["en", "kn", "hi", "ta"];
const i18n = "packages/i18n/src";
const templates = "services/api/internal/notify/templates";
const errorPages = "static/error-pages";
const rows = [];
const missing = [];

function add(area, key, texts) {
  for (const [i, language] of languages.entries()) {
    if (texts[i] === undefined) missing.push(`${area} ${key}: no ${language} text`);
  }
  rows.push([area, key, ...texts]);
}

// Screen texts: one file per area and language, each exporting one object.
async function area(language, file) {
  const module = await import(pathToFileURL(resolve(i18n, language, file)).href);
  return Object.assign({}, ...Object.values(module));
}

for (const file of readdirSync(join(i18n, "en")).sort()) {
  const texts = await Promise.all(languages.map((language) => area(language, file)));
  for (const key of Object.keys(texts[0])) {
    add(
      basename(file, ".ts"),
      key,
      texts.map((t) => t[key]),
    );
  }
}

// The public menu page's own texts: one file holding all four languages.
const menuPage = await import(pathToFileURL(resolve("apps/public-menu/src/strings.ts")).href);
for (const key of Object.keys(menuPage.strings.en)) {
  add(
    "public menu page",
    key,
    languages.map((language) => menuPage.strings[language][key]),
  );
}

// The other public texts in code: the menu itself, the page behind a table's code and
// the fixed words of the plain menu.
for (const [name, file] of [
  ["menu", "packages/menu-render/src/strings.ts"],
  ["table page", "apps/public-menu/src/test-table/strings.ts"],
]) {
  const { strings } = await import(pathToFileURL(resolve(file)).href);
  for (const key of Object.keys(strings.en)) {
    add(
      name,
      key,
      languages.map((language) => strings[language][key]),
    );
  }
}
const words = JSON.parse(readFileSync("services/api/internal/publicmenu/words.json", "utf8"));
for (const key of Object.keys(words.en)) {
  add(
    "plain menu",
    key,
    languages.map((language) => words[language][key]),
  );
}

// Emails: one template file per email and language, shown whole (subject on the
// first line) without its {{/* comments */}}.
const emails = readdirSync(templates)
  .filter((f) => f.endsWith(".en.txt"))
  .map((f) => f.slice(0, -".en.txt".length))
  .sort();
for (const email of emails) {
  add(
    "email",
    email,
    languages.map((language) =>
      readFileSync(join(templates, `${email}.${language}.txt`), "utf8")
        .replace(/\{\{-?\s*\/\*[\s\S]*?\*\/\s*-?\}\}\n?/g, "")
        .trim(),
    ),
  );
}

// Pages written as HTML (the error pages, the unknown-code page and the main site):
// the headings and paragraphs of each language's section, in order.
const pages = [
  ...readdirSync(errorPages)
    .filter((f) => f.endsWith(".html"))
    .sort()
    .map((f) => ["error page", basename(f, ".html"), join(errorPages, f)]),
  ["error page", "unknown code", "services/api/internal/qr/notfound.html"],
  ["main site", "start", "static/site/index.html"],
  ["main site", "privacy", "static/site/privacy/index.html"],
  ["main site", "not found", "static/site/404.html"],
];
for (const [name, key, path] of pages) {
  const html = readFileSync(path, "utf8");
  const sections = languages.map((language) => {
    const section =
      html.split(new RegExp(`<section lang="${language}"[^>]*>`))[1]?.split("</section>")[0] ?? "";
    return [...section.matchAll(/<(h1|p)>([\s\S]*?)<\/\1>/g)].map((m) =>
      // Only the text between the tags, so no part of a tag can reach the file.
      Array.from(m[2].matchAll(/(?:^|>)([^<>]*)/g), (text) => text[1])
        .join("")
        .replace(/\s+/g, " ")
        .trim(),
    );
  });
  for (let i = 0; i < sections[0].length; i++) {
    add(
      name,
      `${key} ${i + 1}`,
      sections.map((s) => s[i]),
    );
  }
}

if (missing.length > 0) {
  console.error(missing.join("\n"));
  process.exit(1);
}

const cell = (text) => `"${text.replaceAll('"', '""')}"`;
const csv = [["area", "key", "English", "Kannada", "Hindi", "Tamil"], ...rows]
  .map((row) => row.map(cell).join(","))
  .join("\r\n");
// The byte order mark makes a spreadsheet read the file as UTF-8.
writeFileSync("texts-for-review.csv", `\uFEFF${csv}\r\n`);
console.log(`texts-for-review.csv: ${rows.length} texts`);
