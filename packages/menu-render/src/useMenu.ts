import { useState } from "react";
import { find, onOffer, slidesOf } from "./view";
import type { Locale, MenuView } from "./types";

// What the diner has chosen on the page, and what each section of a design then shows.
export function useMenu(view: MenuView, locale: Locale) {
  const [category, setCategory] = useState<string>();
  const [query, setQuery] = useState("");
  const [vegOnly, setVegOnly] = useState(false);
  const filter = { ...(category === undefined ? {} : { category }), vegOnly };
  // Search narrows only the list of dishes; the category and "Veg only" the whole page.
  const picked = find(view, { ...filter, query: "" }, locale);
  const dishes = picked.flatMap((c) => c.dishes);
  return {
    category,
    setCategory,
    query,
    setQuery,
    vegOnly,
    setVegOnly,
    listed: find(view, { ...filter, query }, locale),
    slides: slidesOf({ ...view, categories: picked }),
    bestSellers: dishes.filter((d) => d.highlight === "bestseller"),
    topPicks: dishes.filter((d) => d.highlight === "top_pick"),
    offers: dishes.filter(onOffer),
  };
}
