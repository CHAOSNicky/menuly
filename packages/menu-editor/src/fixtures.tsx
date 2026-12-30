import type { UILocale } from "@menuly/i18n";
import { membership, sessionOf } from "@menuly/dashboard-shell/testing";
import type { Reply } from "@menuly/auth-ui/testing";

// Test helpers for the menu editor: a session that holds the given capabilities and a
// menu read. Values are placeholders.
export const rid = "00000000-0000-0000-0000-0000000000a1";
export const base = `/api/restaurants/${rid}`;

export const OWNER_CAPS = [
  "dashboard.view",
  "content.draft.edit",
  "content.approve",
  "content.dietary_attributes.set",
  "catalog.structure.manage",
  "catalog.item.create",
  "catalog.visibility.update",
  "catalog.price.update",
  "catalog.availability.update",
  "catalog.unavailable_rule.update",
  "catalog.tax_display.update",
];
export const STAFF_CAPS = [
  "dashboard.view",
  "catalog.price.update",
  "catalog.availability.update",
  "catalog.unavailable_rule.update",
];

export const adminBase = `/api/admin/restaurants/${rid}`;

// A signed-in Menuly team member holding the given internal capabilities.
export function adminSession(internalCapabilities: string[], locale: UILocale = "en"): Reply {
  const reply = sessionOf({ kind: "internal", internalCapabilities });
  const body = reply.body as { user: object };
  return { body: { ...body, user: { ...body.user, kind: "internal", ui_locale: locale } } };
}

export function session(capabilities: string[], locale: UILocale = "en"): Reply {
  const reply = sessionOf({
    kind: "restaurant",
    memberships: [membership(rid, "E2E Cafe", capabilities)],
  });
  const body = reply.body as { user: object };
  return { body: { ...body, user: { ...body.user, ui_locale: locale } } };
}

export const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
export const cat = { breakfast: id(11), beverages: id(12) };
export const item = { dosa: id(21), coffee: id(22), special: id(23) };

function draft(name: string, over: Record<string, unknown> = {}) {
  return {
    revision_id: id(900),
    revision_no: 1,
    version: 1,
    state: "draft",
    review_comment: null as string | null,
    content_sha256: "a".repeat(64),
    content: {
      name_en: name,
      description_en: null,
      ingredients_en: [],
      portion_en: null,
      dietary_class: null,
      jain_friendly: false,
      vegan: false,
      allergen_state: "not_provided",
      allergen_codes: [],
      offers: [] as { price_entry_id: string; amount_paise: number }[],
      offer_valid_from: null as string | null,
      offer_valid_to: null as string | null,
      cook_minutes: null as number | null,
      spice_level: null as number | null,
      serves_min: null as number | null,
      serves_max: null as number | null,
      calories_kcal: null as number | null,
      highlight: null as string | null,
      pairs_with: [] as string[],
      ...over,
    },
    provenance: { name_en: "team_entered" },
    dietary_state: "none",
  };
}

function menuItem(
  iid: string,
  categoryId: string,
  name: string,
  over: Record<string, unknown> = {},
  content: Record<string, unknown> = {},
) {
  return {
    id: iid,
    category_id: categoryId,
    price_mode: "listed",
    prices: [{ id: id(300), label_code: null, label_custom: null, amount_paise: 3000 }],
    availability: "available",
    unavailable_display: null,
    visibility: "visible",
    version: 1,
    name,
    draft: draft(name, content),
    approved: null,
    ...over,
  };
}

export function menu(over: Record<string, unknown> = {}) {
  return {
    onboarding: "open",
    live_state: "not_published",
    settings: {
      tax_display: "not_specified",
      unavailable_default: "hide",
      search_indexable: true,
      version: 1,
    },
    categories: [
      {
        id: cat.breakfast,
        name: "Breakfast",
        sort_order: 0,
        visibility: "visible",
        version: 1,
        items: [
          menuItem(
            item.dosa,
            cat.breakfast,
            "Masala Dosa",
            {
              prices: [
                { id: id(301), label_code: "half", label_custom: null, amount_paise: 6000 },
                { id: id(302), label_code: "full", label_custom: null, amount_paise: 10000 },
              ],
            },
            { dietary_class: "veg", allergen_state: "contains", allergen_codes: ["milk"] },
          ),
          menuItem(item.special, cat.breakfast, "Chef's Special", {
            price_mode: "on_request",
            prices: [],
          }),
        ],
      },
      {
        id: cat.beverages,
        name: "Beverages",
        sort_order: 1,
        visibility: "visible",
        version: 1,
        items: [menuItem(item.coffee, cat.beverages, "Filter Coffee")],
      },
    ],
    ...over,
  };
}

// The menu read of a role that does not edit drafts (Staff, Support): every `draft` is null,
// the item's `name` is still there.
export function menuWithoutDrafts() {
  const m = menu();
  for (const category of m.categories) {
    for (const item of category.items as { draft: unknown }[]) item.draft = null;
  }
  return m;
}

type FixtureMenu = ReturnType<typeof menu>;

function findItem(m: FixtureMenu, iid: string) {
  for (const category of m.categories) {
    const found = category.items.find((i) => i.id === iid);
    if (found) return found;
  }
  throw new Error(`no fixture item ${iid}`);
}

// An item's open revision with the given state, comment and content fields.
export function setDraft(
  m: FixtureMenu,
  iid: string,
  patch: { state?: string; review_comment?: string | null; content?: Record<string, unknown> },
): FixtureMenu {
  const found = findItem(m, iid);
  if (found.draft === null) throw new Error("no draft");
  const { content, ...rest } = patch;
  Object.assign(found.draft, rest);
  Object.assign(found.draft.content, content ?? {});
  return m;
}
