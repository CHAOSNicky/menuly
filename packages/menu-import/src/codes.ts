import type { MessageKey } from "@menuly/i18n";

// The text of each code the server can answer with. An unknown code gets a general text.
const FAILURES = [
  "daily_page_limit",
  "daily_translation_limit",
  "provider_rate_limited",
  "provider_unavailable",
  "provider_refused",
  "provider_not_configured",
  "page_missing",
  "read_failed",
  "translate_failed",
  "texts_refused",
] as const;

const REJECTIONS = [
  "too_large",
  "wrong_type",
  "too_many_pixels",
  "too_many_pages",
  "password_protected",
  "unreadable",
] as const;

const FIELDS: Record<string, MessageKey> = {
  name_required: "menuImport.field.name_required",
  too_long: "menuImport.field.too_long",
  text_too_long: "menuImport.field.too_long",
  invalid: "menuImport.field.invalid",
  text_invalid: "menuImport.field.invalid",
  control_character: "menuImport.field.invalid",
  label_invalid: "menuImport.field.invalid",
  label_unknown: "menuImport.field.invalid",
  wrong_script: "menuImport.field.wrong_script",
  label_required: "menuImport.field.label_required",
  label_duplicate: "menuImport.field.label_duplicate",
  amount_invalid: "menuImport.field.amount_invalid",
  entries_count: "menuImport.field.entries_count",
  category_missing: "menuImport.field.category_missing",
  category_not_accepted: "menuImport.field.category_not_accepted",
};

export function failureKey(code: string): MessageKey {
  const known = FAILURES.find((c) => c === code);
  return `menuImport.failure.${known ?? "read_failed"}`;
}

export function rejectionKey(code: string): MessageKey {
  if (code === "heic_not_supported") return "menuImport.error.heic_not_supported";
  if (code === "menu_file_limit") return "upload.error.menu_file_limit";
  const known = REJECTIONS.find((c) => c === code);
  return `menuImport.rejected.${known ?? "unreadable"}`;
}

export function fieldKey(code: string): MessageKey {
  return FIELDS[code] ?? "menuImport.field.other";
}
