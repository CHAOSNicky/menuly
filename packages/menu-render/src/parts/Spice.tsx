import { t } from "../strings";
import type { DishView, Locale } from "../types";

// The spice level as dots, and in words.
export function Spice({ level, locale }: { level: DishView["spice"]; locale: Locale }) {
  if (!level) return null;
  return (
    <span className="mr-spice">
      <span aria-hidden="true">{"🌶".repeat(level)}</span>
      <span className="mr-sr" lang={locale}>
        {t(locale, "spice", { level: t(locale, `spice${level}`) })}
      </span>
    </span>
  );
}
