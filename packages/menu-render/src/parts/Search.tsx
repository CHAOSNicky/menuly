import { t } from "../strings";
import type { Locale } from "../types";

// Search and "Veg only" (design note 10).
export function Search({
  query,
  onQuery,
  vegOnly,
  onVegOnly,
  locale,
}: {
  query: string;
  onQuery: (query: string) => void;
  vegOnly: boolean;
  onVegOnly: (on: boolean) => void;
  locale: Locale;
}) {
  return (
    <div className="mr-search" lang={locale}>
      <input
        type="search"
        value={query}
        aria-label={t(locale, "search")}
        placeholder={t(locale, "search")}
        onChange={(e) => onQuery(e.target.value)}
      />
      <button
        type="button"
        className="mr-veg-only"
        aria-pressed={vegOnly}
        onClick={() => onVegOnly(!vegOnly)}
      >
        {t(locale, "vegOnly")}
      </button>
    </div>
  );
}
