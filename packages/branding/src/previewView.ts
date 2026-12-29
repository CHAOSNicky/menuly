import type { components } from "@menuly/api-client";
import type { DishView, MenuView, Picture, Words } from "@menuly/menu-render";

export type MenuPreview = components["schemas"]["MenuPreview"];
type PreviewDish = components["schemas"]["PreviewDish"];

export type Template = MenuView["template"];
export const TEMPLATES: Template[] = ["ember", "blossom"];
export const templateOf = (key: string): Template => (key === "blossom" ? "blossom" : "ember");

// What the Branding form holds: the version's content, the number of reviews as typed.
export interface BrandingForm {
  display_name: string;
  slogan: string;
  description: string;
  template: Template;
  // "": the design's own.
  main_colour: string;
  accent_colour: string;
  effects: boolean;
  logo: string | null;
  cover: string | null;
  google_rating: string;
  google_reviews: string;
}

// The form of a menu as it is saved.
export function formOf(body: MenuPreview): BrandingForm {
  return {
    display_name: body.name.en,
    slogan: body.slogan?.en ?? "",
    description: body.description?.en ?? "",
    template: templateOf(body.template),
    main_colour: body.main_colour,
    accent_colour: body.accent_colour,
    effects: body.effects,
    logo: body.logo,
    cover: body.cover,
    google_rating: body.google_rating,
    google_reviews: body.google_reviews ? String(body.google_reviews) : "",
  };
}

// A picture at several widths; `width` names the query parameter of its link.
function picture(
  url: string,
  param: "w" | "width",
  widths: number[],
  [width, height]: [number, number],
): Picture {
  const at = (w: number) => `${url}?${param}=${w}`;
  return {
    src: at(width),
    srcSet: widths.map((w) => `${at(w)} ${w}w`).join(", "),
    width,
    height,
  };
}

// The saved words while the English text is the saved one; a changed text has no
// translation yet.
const edited = (saved: Words | null | undefined, now: string): Words | undefined => {
  const text = now.trim();
  if (saved && text === saved.en) return saved;
  return text ? { en: text } : undefined;
};

function dishView(dish: PreviewDish, base: string): DishView {
  const serves = dish.serves_min ?? dish.serves_max;
  return {
    id: dish.id,
    name: dish.names,
    ...(dish.descriptions ? { description: dish.descriptions } : {}),
    ingredients: dish.ingredients,
    ...(dish.portions ? { portion: dish.portions } : {}),
    ...(dish.photo
      ? {
          photo: picture(
            `${base}/preview/photos/${dish.photo}/image`,
            "w",
            [320, 640, 1280],
            [640, 640],
          ),
        }
      : {}),
    available: dish.available,
    diet: dish.dietary_class,
    jain: dish.jain_friendly,
    vegan: dish.vegan,
    allergens: { state: dish.allergen_state, codes: dish.allergen_codes },
    prices: dish.prices.map((p) => ({
      id: p.id,
      ...(p.label ? { label: p.label } : {}),
      paise: p.amount_paise,
      ...(p.offer_paise !== null ? { offerPaise: p.offer_paise } : {}),
    })),
    ...(dish.cook_minutes !== null ? { cookMinutes: dish.cook_minutes } : {}),
    ...(dish.spice_level !== null ? { spice: dish.spice_level as 1 | 2 | 3 | 4 | 5 } : {}),
    ...(serves !== null ? { serves: [serves, dish.serves_max ?? serves] as [number, number] } : {}),
    ...(dish.calories_kcal !== null ? { kcal: dish.calories_kcal } : {}),
    ...(dish.highlight ? { highlight: dish.highlight } : {}),
    pairsWith: dish.pairs_with,
  };
}

/**
 * What a design draws from the API's preview, with the form's unsaved changes over it.
 * `base` is the branding path of the restaurant, which the pictures are read from.
 */
export function previewView(body: MenuPreview, base: string, unsaved?: BrandingForm): MenuView {
  const form = unsaved ?? formOf(body);
  const name = edited(body.name, form.display_name) ?? body.name;
  const slogan = edited(body.slogan, form.slogan);
  const description = edited(body.description, form.description);
  const place = [body.locality, body.city].filter(Boolean).join(", ");
  const reviews = Number(form.google_reviews);
  const pictureOf = (asset: string, widths: number[], size: [number, number]) =>
    picture(`${base}/pictures/${asset}/image`, "width", widths, size);
  const attribute = body.words["dietary_attribute"] ?? {};
  const diet = { ...body.words["dietary"] };
  if (attribute["jain_friendly"]) diet["jain"] = attribute["jain_friendly"];
  if (attribute["vegan"]) diet["vegan"] = attribute["vegan"];
  return {
    template: form.template,
    name,
    ...(slogan ? { slogan } : {}),
    ...(description ? { description } : {}),
    ...(place ? { place } : {}),
    ...(form.logo ? { logo: pictureOf(form.logo, [96, 192, 384], [192, 192]) } : {}),
    ...(form.cover ? { cover: pictureOf(form.cover, [640, 1280], [1280, 720]) } : {}),
    ...(form.main_colour ? { mainColour: form.main_colour } : {}),
    ...(form.accent_colour ? { accentColour: form.accent_colour } : {}),
    effects: form.effects,
    ...(form.google_rating && reviews > 0
      ? { google: { rating: form.google_rating, reviews } }
      : {}),
    languages: body.languages,
    taxDisplay: body.tax_display as MenuView["taxDisplay"],
    categories: body.categories.map((c) => ({
      id: c.id,
      name: c.names,
      dishes: c.dishes.map((d) => dishView(d, base)),
    })),
    words: { diet, allergens: body.words["allergen"] ?? {} },
  };
}
