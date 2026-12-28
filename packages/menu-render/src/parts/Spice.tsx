import { t } from "../strings";
import { Flame } from "./icons";
import type { DishView, Locale } from "../types";

// The spice level as flames out of five, and in words.
export function Spice({ level, locale }: { level: DishView["spice"]; locale: Locale }) {
  if (!level) return null;
  return (
    <span className="mr-spice">
      {[1, 2, 3, 4, 5].map((n) => (
        <span key={n} className={n <= level ? undefined : "mr-unlit"} aria-hidden="true">
          <Flame />
        </span>
      ))}
      <span className="mr-sr" lang={locale}>
        {t(locale, "spice", { level: t(locale, `spice${level}`) })}
      </span>
    </span>
  );
}
