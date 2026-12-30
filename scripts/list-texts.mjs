// Writes texts-for-review.csv for the native speakers (D-139): every screen text,
// email and static error page, with the four languages side by side. The file is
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

// Error pages: the headings and paragraphs of each language's section, in order.
for (const page of readdirSync(errorPages)
  .filter((f) => f.endsWith(".html"))
  .sort()) {
  const html = readFileSync(join(errorPages, page), "utf8");
  const sections = languages.map((language) => {
    const section = html.split(`<section lang="${language}">`)[1]?.split("</section>")[0] ?? "";
    return [...section.matchAll(/<(h1|p)>([\s\S]*?)<\/\1>/g)].map((m) =>
      m[2].replace(/\s+/g, " ").trim(),
    );
  });
  for (let i = 0; i < sections[0].length; i++) {
    add(
      "error page",
      `${basename(page, ".html")} ${i + 1}`,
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
