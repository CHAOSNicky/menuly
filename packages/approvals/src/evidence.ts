import type { components } from "@menuly/api-client";
import type { MessageKey } from "@menuly/i18n";
import { istToIso } from "./ist";

export type EvidenceRequest = components["schemas"]["Evidence"];
export type EvidenceMember = components["schemas"]["Member"];
export type EvidenceMethod = NonNullable<EvidenceRequest["method"]>;
export const EVIDENCE_METHODS: EvidenceMethod[] = ["whatsapp", "phone", "in_person", "email"];
export const MAX_NOTE = 2000;

// What is typed in the evidence fields; `agreedAt` is a `datetime-local` value in India time.
export interface EvidenceValue {
  method: EvidenceMethod | "";
  agreedBy: string;
  agreedAt: string;
  note: string;
}

export const emptyEvidence: EvidenceValue = { method: "", agreedBy: "", agreedAt: "", note: "" };

// Field errors by field name (`method`, `agreed_by_user_id`, `agreed_at`, `note`, `form`).
export type FieldErrors = Record<string, MessageKey>;

// The evidence to send, or the field errors to show; nothing is sent when a field is wrong.
// The server checks the same rules again (and the ones it alone can: who may agree, the
// lower bound of the date). An external approval has no `agreed_by_user_id` (`withAgreedBy`
// false): the approver is who agreed.
export function toEvidence(
  value: EvidenceValue,
  options: { withAgreedBy?: boolean; now?: number } = {},
): { evidence: EvidenceRequest } | { errors: FieldErrors } {
  const withAgreedBy = options.withAgreedBy ?? true;
  const errors: FieldErrors = {};
  if (value.method === "") errors["method"] = "evidence.error.required";
  if (withAgreedBy && value.agreedBy === "")
    errors["agreed_by_user_id"] = "evidence.error.required";
  const agreedAt = istToIso(value.agreedAt);
  if (agreedAt === null) errors["agreed_at"] = "evidence.error.required";
  else if (Date.parse(agreedAt) > (options.now ?? Date.now())) {
    errors["agreed_at"] = "evidence.error.agreed_at_future";
  }
  const note = value.note.trim();
  if (note === "") errors["note"] = "evidence.error.required";
  else if (note.length > MAX_NOTE) errors["note"] = "evidence.error.note_invalid";
  if (Object.keys(errors).length > 0 || value.method === "" || agreedAt === null) return { errors };
  return {
    evidence: {
      method: value.method,
      ...(withAgreedBy ? { agreed_by_user_id: value.agreedBy } : {}),
      agreed_at: agreedAt,
      note,
    },
  };
}

// The refusals of the whole evidence block (field `evidence`) and of one of its fields.
const FORM_MESSAGE: Record<string, MessageKey> = {
  evidence_required: "evidence.error.evidence_required",
  external_not_allowed_dietary: "item.error.external_not_allowed_dietary",
};
const CODE_MESSAGE: Record<string, MessageKey> = {
  note_invalid: "evidence.error.note_invalid",
  agreed_at_invalid: "evidence.error.agreed_at_invalid",
  agreed_by_invalid: "evidence.error.agreed_by_invalid",
  approver_invalid: "evidence.error.agreed_by_invalid",
  required: "evidence.error.required",
};

// The `evidence` and `evidence.<field>` entries of a 422 `errors` map as messages by field;
// `evidence` alone (a missing or refused block) is shown as `form`. Other entries are left
// to the caller.
export function evidenceErrorsFrom(errors: Record<string, string>): FieldErrors {
  const out: FieldErrors = {};
  for (const [field, code] of Object.entries(errors)) {
    if (field !== "evidence" && !field.startsWith("evidence.")) continue;
    const name = field === "evidence" ? "form" : field.slice("evidence.".length);
    out[name] =
      (field === "evidence" ? FORM_MESSAGE[code] : undefined) ??
      CODE_MESSAGE[code] ??
      "evidence.error.invalid";
  }
  return out;
}
