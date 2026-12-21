import { useAuth } from "@menuly/auth-ui";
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
  // Approval (T8): the Owner or a Manager approves in the app; the Platform Owner approves
  // their own edit; the team approves on the restaurant's behalf or records an approval given
  // outside the app, with evidence; `review` sends an item in internal review to the Owner or
  // returns it; `dietary` sets Jain-friendly and Vegan (D-16).
  approve: ["content.approve", null],
  own_approve: [null, "restaurants.own_edit.approve"],
  on_behalf: [null, "restaurants.content.approve"],
  external: [null, "content.external_approval.record"],
  review: [null, "content.review"],
  dietary: ["content.dietary_attributes.set", "restaurants.dietary_attributes.set"],
} as const;

export type Action = keyof typeof ACTIONS;

// Creating an item also needs the right to edit its draft (design note, routes table).
export function useCan(api: MenuApiKind, rid: string): (action: Action | "create_item") => boolean {
  const { state } = useAuth();
  if (state.status !== "signed_in") return () => false;
  const { session } = state;
  const held = (capability: string | null | undefined): boolean =>
    capability != null &&
    (api === "admin"
      ? session.internal_capabilities.includes(capability)
      : (session.memberships
          .find((m) => m.restaurant_id === rid)
          ?.capabilities.includes(capability) ?? false));
  const can = (action: Action) => held(ACTIONS[action][api === "admin" ? 1 : 0]);
  return (action) =>
    action === "create_item"
      ? api === "admin"
        ? can("draft")
        : held("catalog.item.create") && can("draft")
      : can(action);
}
