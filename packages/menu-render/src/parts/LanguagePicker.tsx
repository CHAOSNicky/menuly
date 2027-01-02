import { t } from "../strings";
import type { Locale } from "../types";

// Each language is named in its own script.
export const languageNames: Record<Locale, string> = {
  en: "English",
  kn: "ಕನ್ನಡ",
  hi: "हिन्दी",
  ta: "தமிழ்",
};

export function LanguagePicker({
  languages,
  locale,
  onLocale,
}: {
  languages: Locale[];
  locale: Locale;
  onLocale: (locale: Locale) => void;
}) {
  if (languages.length < 2) return null;
  return (
    <div className="mr-languages" role="group" aria-label={t(locale, "language")}>
      {languages.map((code) => (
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
