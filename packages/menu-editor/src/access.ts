import { useAuth } from "@menuly/auth-ui";
import { useReadOnly } from "@menuly/dashboard-shell";
import type { MenuApiKind } from "./menuApi";

// What a person may do on the menu screens. Each action is held through one capability of
// the restaurant (a membership) or one of the Menuly team (D-41, doc 04 §6). Hiding a
// control is not a control: the server checks every request.
// A `null` entry means the action does not exist for that kind of user.
const ACTIONS = {
  structure: ["catalog.structure.manage", "restaurants.draft.edit"],
  visibility: ["catalog.visibility.update", "restaurants.visibility.update"],
  draft: ["content.draft.edit", "restaurants.draft.edit"],
  price: ["catalog.price.update", "restaurants.price.update"],
  availability: ["catalog.availability.update", "restaurants.availability.update"],
  rule: ["catalog.unavailable_rule.update", "restaurants.unavailable_rule.update"],
  tax: ["catalog.tax_display.update", "restaurants.tax_display.update"],
  // The restaurant-wide unavailable default is held with the tax display, not with the rule
  // of each item (founder, 2026-12-19).
  default: ["catalog.tax_display.update", "restaurants.tax_display.update"],
  // A restaurant's Save is approved at once, so it needs `approve` too (D-116);
  // `dietary` sets Jain-friendly and Vegan (D-16).
  approve: ["content.approve", null],
  dietary: ["content.dietary_attributes.set", "restaurants.dietary_attributes.set"],
} as const;

export type Action = keyof typeof ACTIONS;

// Adding, changing or removing a dish's photo needs all of them (D-182).
const PHOTO = [
  ["photos.supplied.upload", "photos.approve", "photos.rights.confirm"],
  ["restaurants.photos.upload", "restaurants.photos.rights_record"],
] as const;

// Editing an item's content needs the draft right and, in the restaurant, approval;
// creating one needs the item right too.
export function useCan(
  api: MenuApiKind,
  rid: string,
): (action: Action | "edit_content" | "create_item" | "photo") => boolean {
  const { state } = useAuth();
  const readOnly = useReadOnly();
  // A read-only restaurant changes nothing (D-31); the team's screens are not its own.
  if (state.status !== "signed_in" || (api === "restaurant" && readOnly)) return () => false;
  const { session } = state;
  const held = (capability: string | null | undefined): boolean =>
    capability != null &&
    (api === "admin"
      ? session.internal_capabilities.includes(capability)
      : (session.memberships
          .find((m) => m.restaurant_id === rid)
          ?.capabilities.includes(capability) ?? false));
  const can = (action: Action) => held(ACTIONS[action][api === "admin" ? 1 : 0]);
  const editContent = () => can("draft") && (api === "admin" || can("approve"));
  return (action) => {
    if (action === "photo") return PHOTO[api === "admin" ? 1 : 0].every(held);
    if (action === "edit_content") return editContent();
    if (action !== "create_item") return can(action);
    return editContent() && (api === "admin" || held("catalog.item.create"));
  };
}
