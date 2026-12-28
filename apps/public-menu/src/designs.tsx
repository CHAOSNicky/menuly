// A development page that draws the sample menu in a design, for the browser tests of
// the designs. It is not part of the build: only index.html is.
import { fixture, Menu } from "@menuly/menu-render";
import type { Locale, MenuView } from "@menuly/menu-render";
import { StrictMode, useState } from "react";
import { createRoot } from "react-dom/client";

// Names as long as a restaurant may type, without a place to break in the middle of a word.
const LONG = {
  en: "Slow cooked ",
  kn: "ಮಸಾಲೆದೋಸೆಯವಿಶೇಷ ",
  ta: "மசாலாதோசைசிறப்பு ",
  hi: "मसालादोसाविशेष ",
};
const long = (locale: Locale) => LONG[locale].repeat(10).slice(0, 100).trim();

const query = new URLSearchParams(window.location.search);

const view: MenuView = {
  ...fixture,
  template: query.get("design") === "blossom" ? "blossom" : "ember",
  effects: query.get("effects") !== "0",
  categories: query.has("long")
    ? fixture.categories.map((c) => ({
        ...c,
        dishes: c.dishes.map((d) => ({
          ...d,
          name: { en: long("en"), kn: long("kn"), hi: long("hi"), ta: long("ta") },
        })),
      }))
    : fixture.categories,
};

function Page() {
  const [locale, setLocale] = useState<Locale>((query.get("lang") as Locale | null) ?? "en");
  return <Menu view={view} locale={locale} onLocale={setLocale} />;
}

const root = document.getElementById("root");
if (root) {
  createRoot(root).render(
    <StrictMode>
      <Page />
    </StrictMode>,
  );
}
