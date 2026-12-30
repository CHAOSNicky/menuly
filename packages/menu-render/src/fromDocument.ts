import type { components } from "@menuly/api-client";
import { dietWords, dishView } from "./apiDish";
import type { MenuView, Picture } from "./types";

// The public answer of a live menu, as a diner's page receives it.
export type PublicMenu = components["schemas"]["PublicMenu"];
type PublicPicture = components["schemas"]["PublicPicture"];

// The public files of a picture, at each of its widths; the widest is the one a
// browser without a choice shows.
function picture(of: PublicPicture): Picture {
  const file = (width: number, type: string) => `/media/${of.name}-${width}.${type}`;
  const set = (type: string) => of.widths.map((w) => `${file(w, type)} ${w}w`).join(", ");
  return {
    src: file(of.width, "jpg"),
    srcSet: set("jpg"),
    webpSrcSet: set("webp"),
    width: of.width,
    height: of.height,
  };
}

// The public answer as a design draws it. Its words are in English and in the
// language it was asked in; the design picks between them when it draws.
export function fromDocument(doc: PublicMenu): MenuView {
  const place = [doc.locality, doc.city].filter(Boolean).join(", ");
  return {
    template: doc.template,
    name: doc.name,
    ...(doc.slogan ? { slogan: doc.slogan } : {}),
    ...(doc.description ? { description: doc.description } : {}),
    ...(place ? { place } : {}),
    ...(doc.logo ? { logo: picture(doc.logo) } : {}),
    ...(doc.cover ? { cover: picture(doc.cover) } : {}),
    ...(doc.main_colour ? { mainColour: doc.main_colour } : {}),
    ...(doc.accent_colour ? { accentColour: doc.accent_colour } : {}),
    effects: doc.effects,
    ...(doc.google_rating && doc.google_reviews > 0
      ? { google: { rating: doc.google_rating, reviews: doc.google_reviews } }
      : {}),
    languages: doc.languages,
    taxDisplay: doc.tax_display,
    categories: doc.categories.map((c) => ({
      id: c.id,
      name: c.names,
      dishes: c.dishes.map((d) => dishView(d, picture, (label) => doc.price_labels[label])),
    })),
    words: {
      diet: dietWords(doc.words.dietary, doc.words.dietary_attribute),
      allergens: doc.words.allergen,
    },
  };
}
