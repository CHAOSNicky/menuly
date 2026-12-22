import { useId, useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { EvidenceFields } from "./EvidenceFields";
import { emptyEvidence, evidenceErrorsFrom, toEvidence } from "./evidence";
import type { EvidenceMember, EvidenceRequest, FieldErrors } from "./evidence";

export type ExternalResult = {
  ok: boolean;
  status: number;
  errors?: Record<string, string> | undefined;
};

// "Record the restaurant's approval": an approval of the waiting translations given outside
// the app, with who approved and the evidence (D-110). `onRecord` handles every other refusal.
export function ExternalApproval({
  open,
  onOpen,
  members,
  busy,
  onRecord,
}: {
  open: boolean;
  onOpen: (open: boolean) => void;
  members: EvidenceMember[];
  busy: boolean;
  onRecord: (approver: string, evidence: EvidenceRequest) => Promise<ExternalResult>;
}) {
  const t = useT();
  const id = useId();
  const [approver, setApprover] = useState("");
  const [approverError, setApproverError] = useState<MessageKey | null>(null);
  const [evidence, setEvidence] = useState(emptyEvidence);
  const [errors, setErrors] = useState<FieldErrors>({});

  async function record() {
    setApproverError(null);
    setErrors({});
    const built = toEvidence(evidence, { withAgreedBy: false });
    if (approver === "") setApproverError("actions.approver.choose");
    if ("errors" in built) return setErrors(built.errors);
    if (approver === "") return;
    const result = await onRecord(approver, built.evidence);
    if (result.ok) {
      onOpen(false);
      setEvidence(emptyEvidence);
      setApprover("");
    } else if (result.status === 422) {
      const all = result.errors ?? {};
      if (all["approver_user_id"]) setApproverError("evidence.error.agreed_by_invalid");
      setErrors(evidenceErrorsFrom(all));
    }
  }

  if (!open) {
    return (
      <button type="button" className="auth-secondary" onClick={() => onOpen(true)}>
        {t("review.external")}
      </button>
    );
  }
  return (
    <div className="shell-panel">
      <div className="auth-field">
        <label htmlFor={`${id}-approver`}>{t("actions.approver")}</label>
        <select
          id={`${id}-approver`}
          value={approver}
          aria-invalid={approverError ? true : undefined}
          aria-describedby={approverError ? `${id}-approver-error` : undefined}
          onChange={(e) => setApprover(e.target.value)}
        >
          <option value="">{t("actions.approver.choose")}</option>
          {members
            .filter((m) => m.status === "active" && m.can_approve)
            .map((m) => (
              <option key={m.user_id} value={m.user_id}>
                {`${m.full_name} (${m.email})`}
              </option>
            ))}
        </select>
        {approverError ? (
          <p id={`${id}-approver-error`} className="auth-error auth-field-error">
            {t(approverError)}
          </p>
        ) : null}
      </div>
      <EvidenceFields
        value={evidence}
        onChange={setEvidence}
        members={members}
        errors={errors}
        withAgreedBy={false}
      />
      <div className="shell-confirm">
        <button
          type="button"
          className="auth-primary"
          disabled={busy}
          onClick={() => void record()}
        >
          {t("actions.confirm")}
        </button>
        <button type="button" className="auth-link-button" onClick={() => onOpen(false)}>
          {t("actions.cancel")}
        </button>
      </div>
    </div>
  );
}
