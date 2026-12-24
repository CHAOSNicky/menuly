import type { components } from "@menuly/api-client";
import type { MessageKey } from "@menuly/i18n";
import type { MenuApiKind } from "./menuApi";

export type PhotoSource = components["schemas"]["PhotoSource"];

// The points of the check of a photo (D-66, D-99).
export const CHECKLISTS = {
  restaurant_original: [
    "actual_dish",
    "no_added_or_removed_ingredients",
    "no_portion_change",
    "no_material_change",
  ],
  ai_generated: ["matches_description", "no_absent_ingredients", "resembles_actual_dish"],
} as const satisfies Record<PhotoSource, readonly string[]>;

// What the person who saves says about new photos.
export interface PhotoTermsValue {
  confirmed: boolean;
  source: PhotoSource | "";
  checklist: Record<string, boolean>;
}

export const EMPTY_TERMS: PhotoTermsValue = { confirmed: false, source: "", checklist: {} };

export interface PhotoTermsErrors {
  confirmed?: MessageKey;
  source?: MessageKey;
  checklist?: MessageKey;
}

// Whether the save needs the tick: always the restaurant's, and after onboarding the
// team's for the restaurant's own photos (D-183).
export function needsTick(api: MenuApiKind, ended: boolean, value: PhotoTermsValue): boolean {
  return api === "restaurant" || (ended && value.source === "restaurant_original");
}

// The terms of a request with new photos, or what is still missing.
export function photoTerms(
  api: MenuApiKind,
  ended: boolean,
  value: PhotoTermsValue,
):
  | { body: Pick<components["schemas"]["PhotoSaveRequest"], "source" | "confirmed" | "checklist"> }
  | { errors: PhotoTermsErrors } {
  if (api === "restaurant") {
    return value.confirmed
      ? { body: { confirmed: true } }
      : { errors: { confirmed: "photo.error.tick" } };
  }
  if (value.source === "") return { errors: { source: "photo.error.source" } };
  const points: readonly string[] = CHECKLISTS[value.source];
  const errors: PhotoTermsErrors = {};
  if (!points.every((point) => value.checklist[point])) {
    errors.checklist = "photo.error.checklist";
  }
  const tick = needsTick(api, ended, value);
  if (tick && !value.confirmed) errors.confirmed = "photo.error.tick";
  if (Object.keys(errors).length > 0) return { errors };
  return {
    body: {
      source: value.source,
      checklist: Object.fromEntries(points.map((point) => [point, true])),
      ...(tick ? { confirmed: true } : {}),
    },
  };
}
