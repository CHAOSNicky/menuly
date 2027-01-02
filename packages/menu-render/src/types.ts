import type { ReactNode } from "react";

export type Locale = "en" | "kn" | "hi" | "ta";

export type Words = Partial<Record<Locale, string>> & { en: string };

export interface Picture {
  // The picture every browser shows (JPEG where there are two formats).
  src: string;
  srcSet?: string;
  // The same widths as WebP.
  webpSrcSet?: string;
  width: number;
  height: number;
}

export interface PriceView {
  id: string;
  label?: Words;
  paise: number;
  // Set only while an offer is valid.
  offerPaise?: number;
}

export interface DishView {
  id: string;
  name: Words;
  description?: Words;
  ingredients: Words[];
  portion?: Words;
  photo?: Picture;
  available: boolean;
  diet: "veg" | "non_veg" | "egg" | null;
  jain: boolean;
  vegan: boolean;
  allergens: { state: "contains" | "none_confirmed" | "not_provided"; codes: string[] };
  // Empty: price on request.
  prices: PriceView[];
  cookMinutes?: number;
  spice?: 1 | 2 | 3 | 4 | 5;
  serves?: [number, number];
  kcal?: number;
  highlight?: "bestseller" | "top_pick";
  pairsWith: string[];
  // Stars of real diners; nothing is drawn without it.
  rating?: { average: number; count: number };
}

export interface CategoryView {
  id: string;
  name: Words;
  dishes: DishView[];
}

export interface MenuView {
  template: "ember" | "blossom";
  name: Words;
  slogan?: Words;
  description?: Words;
  place?: string;
  logo?: Picture;
  cover?: Picture;
  mainColour?: string;
  accentColour?: string;
  effects: boolean;
  google?: { rating: string; reviews: number };
  languages: Locale[];
  taxDisplay: "inclusive" | "exclusive" | "not_specified";
  categories: CategoryView[];
  // The approved vocabulary, by code.
  words: { diet: Record<string, Words>; allergens: Record<string, Words> };
}

// Where later tasks add their own controls; the menu itself only reads.
export interface Slots {
  header?: ReactNode;
  footer?: ReactNode;
  dish?: (d: DishView) => ReactNode;
  detail?: (d: DishView) => ReactNode;
  bar?: ReactNode;
}

export interface MenuProps {
  view: MenuView;
  locale: Locale;
  onLocale: (locale: Locale) => void;
  slots?: Slots;
  // The diner's own page: the phone's Back closes a dish. A preview inside a dashboard
  // leaves the browser's history alone.
  phoneBack?: boolean;
  // The diner's own page: a picture is asked for only when it is near the screen.
  holdPictures?: boolean;
  // Menuly's main site, without a final slash. Where given, the foot links to it.
  siteUrl?: string;
  // Inside a dashboard, not the diner's own page.
  preview?: boolean;
  // Shown until the design's code has arrived.
  loading?: ReactNode;
  // Called once the design is drawn.
  onDrawn?: () => void;
}
