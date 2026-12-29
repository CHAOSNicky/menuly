import type { UILocale } from "@menuly/i18n";
import { AuthGate } from "@menuly/auth-ui";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { membership, sessionOf } from "@menuly/dashboard-shell/testing";
import { ReviewScreen } from "./ReviewScreen";
import type { ItemContent, ReviewApiKind, ReviewPriceEntry, ReviewTarget } from "./approvalsApi";

// Test helpers for the review screens. Values are placeholders.
export const rid = "00000000-0000-0000-0000-0000000000a1";
export const base = `/api/restaurants/${rid}`;
export const adminBase = `/api/admin/restaurants/${rid}`;
export const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
export const REQ = id(500);
export const hash = (n: number) => String(n).repeat(64).slice(0, 64);

export const content = (over: Partial<ItemContent> = {}): ItemContent => ({
  name_en: "Masala Dosa",
  description_en: null,
  ingredients_en: [],
  portion_en: null,
  dietary_class: "veg",
  jain_friendly: false,
  vegan: false,
  allergen_state: "contains",
  allergen_codes: ["milk"],
  offers: [],
  offer_valid_from: null,
  offer_valid_to: null,
  cook_minutes: null,
  spice_level: null,
  serves_min: null,
  serves_max: null,
  calories_kcal: null,
  highlight: null,
  pairs_with: [],
  ...over,
});

export const PRICES: ReviewPriceEntry[] = [
  { id: id(301), label_code: "half", label_custom: null, amount_paise: 6000 },
  { id: id(302), label_code: "full", label_custom: null, amount_paise: 12000 },
];

export function target(n: number, over: Partial<ReviewTarget> = {}): ReviewTarget {
  return {
    target_id: id(600 + n),
    decision: "pending",
    comment: null,
    decided_at: null,
    item_id: id(20 + n),
    revision_id: id(700 + n),
    revision_no: 2,
    revision_state: "awaiting_approval",
    content_sha256: hash(n),
    content: content(),
    approved: null,
    changed_fields: ["name_en", "description_en", "dietary_class", "allergen_state"],
    prices: PRICES,
    ...over,
  };
}

export function request(targets: ReviewTarget[], over: Record<string, unknown> = {}) {
  const pending = targets.filter((t) => t.decision === "pending").length;
  return {
    id: REQ,
    title: "December menu",
    state: "sent_to_owner",
    assigned_to: null,
    sent_at: "2026-12-20T04:30:00Z",
    first_viewed_at: null,
    closed_at: null,
    created_at: "2026-12-19T04:30:00Z",
    version: 3,
    target_count: targets.length,
    pending_count: pending,
    approved_count: targets.filter((t) => t.decision === "approved").length,
    changes_requested_count: targets.filter((t) => t.decision === "changes_requested").length,
    targets,
    ...over,
  };
}

export type Routes = Record<string, Reply | ((seen: { body: unknown }) => Reply)>;

export function session(
  api: ReviewApiKind,
  locale: UILocale,
  capabilities: string[] = ["content.approve"],
): Reply {
  const reply =
    api === "admin"
      ? sessionOf({ kind: "internal", internalCapabilities: capabilities })
      : sessionOf({
          kind: "restaurant",
          memberships: [membership(rid, "E2E Cafe", capabilities)],
        });
  const body = reply.body as { user: object };
  return { body: { ...body, user: { ...body.user, ui_locale: locale } } };
}

// Renders the review screen of REQ for a restaurant user or, with `api: "admin"`, a Menuly
// team member.
export function renderReview(
  routes: Routes,
  props: { api?: ReviewApiKind; locale?: UILocale; caps?: string[]; readOnly?: boolean } = {},
) {
  const api = props.api ?? "restaurant";
  const locale = props.locale ?? "en";
  const { client, seen } = scripted({
    "GET /api/auth/session": session(api, locale, props.caps),
    ...routes,
  });
  renderAt(
    <AuthGate app={api === "admin" ? "admin" : "restaurant"} client={client}>
      <ReadOnlyContext.Provider value={props.readOnly ?? false}>
        <ReviewScreen api={api} rid={rid} id={REQ} backTo="/reviews" />
      </ReadOnlyContext.Provider>
    </AuthGate>,
    "/",
    locale,
  );
  return seen;
}
