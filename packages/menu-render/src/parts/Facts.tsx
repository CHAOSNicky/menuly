import { t } from "../strings";
import type { DishView, Locale } from "../types";

// The facts of a dish that the restaurant filled in, and the diners' rating where there is one.
export function Facts({ dish, locale }: { dish: DishView; locale: Locale }) {
  const [from, to] = dish.serves ?? [];
  const facts = [
    dish.rating
      ? t(locale, "rating", {
          rating: dish.rating.average.toFixed(1),
          count: String(dish.rating.count),
        })
      : null,
    dish.cookMinutes ? t(locale, "cook", { n: String(dish.cookMinutes) }) : null,
    from ? t(locale, "serves", { n: from === to ? String(from) : `${from}–${to}` }) : null,
    dish.kcal ? t(locale, "kcal", { n: String(dish.kcal) }) : null,
  ].filter((fact) => fact !== null);
  if (facts.length === 0) return null;
  return (
    <ul className="mr-facts" lang={locale}>
      {facts.map((fact) => (
        <li key={fact}>{fact}</li>
      ))}
    </ul>
  );
}
