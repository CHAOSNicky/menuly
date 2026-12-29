import type { MessageKey } from "@menuly/i18n";
import type { PhotoTermsErrors } from "./photoTerms";

// The 409 answers of the revision routes as messages. The first four mean the item changed
// under the person: the screen reads it again and says so; the others leave it as it is.
export const CONFLICT_MESSAGE: Record<string, MessageKey> = {
  version_conflict: "item.error.version_conflict",
  content_changed: "item.error.content_changed",
  revision_locked: "item.error.revision_locked",
  revision_state: "item.error.revision_state",
  own_edit: "item.error.own_edit",
  not_own_edit: "item.error.not_own_edit",
  in_open_review: "item.error.in_open_review",
  change_request_required: "change_request.locked",
  change_request_invalid: "change_request.invalid",
  onboarding_approval_open: "change_request.waiting",
  photo_original_exists: "photo.error.original_exists",
  draft_save_again: "item.error.draft_save_again",
};
export const RELOADING = new Set([
  "version_conflict",
  "content_changed",
  "revision_locked",
  "revision_state",
]);

// The 422 problems that are not field errors of the content.
export const PROBLEM_MESSAGE: Record<string, MessageKey> = {
  external_not_allowed_dietary: "item.error.external_not_allowed_dietary",
  comment_required: "item.error.comment_required",
  comment_invalid: "item.error.comment_invalid",
};

// The `photo.` field errors of a dish's Save, at the photo or at its terms.
export function photoErrorsFrom(errors: Record<string, string>): {
  field: MessageKey | null;
  original: MessageKey | null;
  terms: PhotoTermsErrors;
} {
  let field: MessageKey | null = null;
  let original: MessageKey | null = null;
  const terms: PhotoTermsErrors = {};
  for (const [name, code] of Object.entries(errors)) {
    if (!name.startsWith("photo.")) continue;
    if (name === "photo.confirmed") terms.confirmed = "photo.error.tick";
    else if (name === "photo.source") terms.source = "photo.error.source";
    else if (name === "photo.checklist") terms.checklist = "photo.error.checklist";
    else if (code === "duplicate") original = "photo.error.same_file";
    else {
      const key = code === "not_ready" ? "photo.error.not_ready" : "photo.error.invalid";
      if (name === "photo.original_asset_id") original = key;
      else field = key;
    }
  }
  return { field, original, terms };
}
