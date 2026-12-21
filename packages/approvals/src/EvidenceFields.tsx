import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { EVIDENCE_METHODS, MAX_NOTE } from "./evidence";
import type { EvidenceMember, EvidenceMethod, EvidenceValue, FieldErrors } from "./evidence";

// Who may be named as having agreed: an active member whose account the server
// says can approve (an active Owner or Manager with an active account).
function agreeing(members: EvidenceMember[]): EvidenceMember[] {
  return members.filter((m) => m.status === "active" && m.can_approve);
}

function FieldError({ id, message }: { id: string; message: MessageKey | undefined }) {
  const t = useT();
  return message ? (
    <p id={id} className="auth-error auth-field-error">
      {t(message)}
    </p>
  ) : null;
}

// The restaurant's agreement given outside the app (D-108): how, who, when and a note. Used
// by an approval on the restaurant's behalf, an external approval and a Platform Owner's own
// dietary edit. `withAgreedBy` is false for an external approval, whose approver is who
// agreed. The date is read in India time.
export function EvidenceFields({
  value,
  onChange,
  members,
  withAgreedBy = true,
  errors = {},
}: {
  value: EvidenceValue;
  onChange: (value: EvidenceValue) => void;
  members: EvidenceMember[];
  withAgreedBy?: boolean;
  errors?: FieldErrors;
}) {
  const t = useT();
  const id = useId();
  const set = (patch: Partial<EvidenceValue>) => onChange({ ...value, ...patch });
  const invalid = (field: string) => (errors[field] ? true : undefined);
  const describe = (field: string) => (errors[field] ? `${id}-${field}-error` : undefined);

  return (
    <fieldset className="menu-prices evidence-fields">
      <legend>{t("evidence.legend")}</legend>
      <p className="auth-hint">{t("evidence.hint")}</p>
      {errors["form"] ? (
        <p role="alert" className="auth-error">
          {t(errors["form"])}
        </p>
      ) : null}
      <div className="auth-field">
        <label htmlFor={`${id}-method`}>{t("evidence.method")}</label>
        <select
          id={`${id}-method`}
          value={value.method}
          aria-invalid={invalid("method")}
          aria-describedby={describe("method")}
          onChange={(e) => set({ method: e.target.value as EvidenceMethod | "" })}
        >
          <option value="">{t("evidence.method.choose")}</option>
          {EVIDENCE_METHODS.map((m) => (
            <option key={m} value={m}>
              {t(`evidence.method.${m}` as MessageKey)}
            </option>
          ))}
        </select>
        <FieldError id={`${id}-method-error`} message={errors["method"]} />
      </div>
      {withAgreedBy ? (
        <div className="auth-field">
          <label htmlFor={`${id}-by`}>{t("evidence.agreed_by")}</label>
          <select
            id={`${id}-by`}
            value={value.agreedBy}
            aria-invalid={invalid("agreed_by_user_id")}
            aria-describedby={describe("agreed_by_user_id")}
            onChange={(e) => set({ agreedBy: e.target.value })}
          >
            <option value="">{t("evidence.agreed_by.choose")}</option>
            {agreeing(members).map((m) => (
              <option key={m.user_id} value={m.user_id}>
                {`${m.full_name} (${m.email})`}
              </option>
            ))}
          </select>
          <FieldError id={`${id}-agreed_by_user_id-error`} message={errors["agreed_by_user_id"]} />
        </div>
      ) : null}
      <div className="auth-field">
        <label htmlFor={`${id}-at`}>{t("evidence.agreed_at")}</label>
        <input
          id={`${id}-at`}
          type="datetime-local"
          value={value.agreedAt}
          aria-invalid={invalid("agreed_at")}
          aria-describedby={describe("agreed_at")}
          onChange={(e) => set({ agreedAt: e.target.value })}
        />
        <FieldError id={`${id}-agreed_at-error`} message={errors["agreed_at"]} />
      </div>
      <div className="auth-field">
        <label htmlFor={`${id}-note`}>{t("evidence.note")}</label>
        <textarea
          id={`${id}-note`}
          rows={3}
          maxLength={MAX_NOTE + 200}
          value={value.note}
          aria-invalid={invalid("note")}
          aria-describedby={describe("note")}
          onChange={(e) => set({ note: e.target.value })}
        />
        <FieldError id={`${id}-note-error`} message={errors["note"]} />
      </div>
    </fieldset>
  );
}
