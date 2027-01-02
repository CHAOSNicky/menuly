import { languageNames } from "@menuly/menu-render";
import type { Locale } from "@menuly/menu-render";
import { LOCALES } from "./language";
import { strings } from "./strings";

// The four languages of the pages that only say something.
export function LanguageSwitch({
  locale,
  onLocale,
}: {
  locale: Locale;
  onLocale: (locale: Locale) => void;
}) {
  return (
    <div className="notice-languages" role="group" aria-label={strings[locale].language}>
      {LOCALES.map((code) => (
        <button
          key={code}
          type="button"
          lang={code}
          aria-pressed={code === locale}
          onClick={() => onLocale(code)}
        >
          {languageNames[code]}
        </button>
      ))}
    </div>
  );
}
