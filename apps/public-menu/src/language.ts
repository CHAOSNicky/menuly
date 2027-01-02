import type { Locale } from "@menuly/menu-render";
import { useEffect } from "react";

export const LOCALES: Locale[] = ["en", "kn", "hi", "ta"];

/** The language of the address (?lang=), else English. */
export function urlLocale(): Locale {
  const asked = new URLSearchParams(window.location.search).get("lang");
  return LOCALES.find((locale) => locale === asked) ?? "en";
}

// The page and its address say which language is on screen, so that a reload keeps it.
// Nothing is stored on the phone.
export function useLanguage(locale: Locale) {
  useEffect(() => {
    document.documentElement.lang = locale;
    const query = new URLSearchParams(window.location.search);
    if (locale === "en") query.delete("lang");
    else query.set("lang", locale);
    const search = query.size > 0 ? `?${query}` : "";
    if (search !== window.location.search) {
      window.history.replaceState(window.history.state, "", window.location.pathname + search);
    }
  }, [locale]);
}
