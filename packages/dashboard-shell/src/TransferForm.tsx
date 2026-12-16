import { useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { FormError, useAuth } from "@menuly/auth-ui";
import { transferOwnership } from "./membersApi";
import type { Member } from "./membersApi";

const EVIDENCE_MAX = 2000;

const refusals: Record<string, MessageKey> = {
  not_active_member: "members.transfer.error.not_active_member",
  already_owner: "members.transfer.error.already_owner",
  no_active_owner: "members.transfer.error.no_active_owner",
  version_conflict: "members.error.version_conflict",
};

// The ownership transfer of the team (D-41, D-101): to an active member, with the
// evidence of the restaurant's agreement, after a confirmation that names the member.
export function TransferForm({
  rid,
  owner,
  members,
  onDone,
  onReload,
}: {
  rid: string;
  owner: Member;
  members: Member[];
  onDone: () => void;
  onReload: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [target, setTarget] = useState("");
  const [evidence, setEvidence] = useState("");
  const [confirming, setConfirming] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<{ target?: MessageKey; evidence?: MessageKey }>(
    {},
  );
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const targetId = useId();
  const evidenceId = useId();
  const evidenceHintId = useId();
  const candidates = members.filter((m) => m.status === "active" && !m.is_owner);
  const chosen = candidates.find((m) => m.user_id === target);

  function review(event: FormEvent) {
    event.preventDefault();
    const found: typeof fieldErrors = {};
    if (!chosen) found.target = "members.transfer.error.choose";
    const text = evidence.trim();
    if (text === "" || [...text].length > EVIDENCE_MAX)
      found.evidence = "members.transfer.error.evidence";
    setFieldErrors(found);
    setProblem(null);
    setConfirming(!found.target && !found.evidence);
  }

  async function send() {
    if (!chosen) return;
    setBusy(true);
    setProblem(null);
    try {
      const result = await transferOwnership(client, rid, {
        new_owner_user_id: chosen.user_id,
        evidence: evidence.trim(),
        version: owner.version,
      });
      if (result.ok) {
        setTarget("");
        setEvidence("");
        setConfirming(false);
        onDone();
        return;
      }
      setConfirming(false);
      setProblem(
        (result.status === 409 && result.code ? refusals[result.code] : undefined) ??
          (result.status === 403 ? "members.error.forbidden" : "auth.error.generic"),
      );
      if (result.status === 409 || result.status === 404) onReload();
    } catch {
      setConfirming(false);
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="shell-panel" onSubmit={review} noValidate>
      <h3>{t("members.transfer.title")}</h3>
      <p>{t("members.transfer.help")}</p>
      <div className="auth-field">
        <label htmlFor={targetId}>{t("members.transfer.new_owner")}</label>
        <select
          id={targetId}
          className="shell-select"
          value={target}
          aria-invalid={fieldErrors.target ? true : undefined}
          onChange={(event) => {
            setTarget(event.target.value);
            setConfirming(false);
          }}
        >
          <option value="">{t("members.transfer.choose")}</option>
          {candidates.map((m) => (
            <option key={m.user_id} value={m.user_id}>
              {m.full_name} ({m.email})
            </option>
          ))}
        </select>
        {fieldErrors.target ? (
          <p className="auth-error auth-field-error">{t(fieldErrors.target)}</p>
        ) : null}
      </div>
      <div className="auth-field">
        <label htmlFor={evidenceId}>{t("members.transfer.evidence")}</label>
        <textarea
          id={evidenceId}
          className="shell-textarea"
          rows={4}
          value={evidence}
          aria-describedby={evidenceHintId}
          aria-invalid={fieldErrors.evidence ? true : undefined}
          onChange={(event) => {
            setEvidence(event.target.value);
            setConfirming(false);
          }}
        />
        <p id={evidenceHintId} className="auth-hint">
          {t("members.transfer.evidence_hint")}
        </p>
        {fieldErrors.evidence ? (
          <p className="auth-error auth-field-error">{t(fieldErrors.evidence)}</p>
        ) : null}
      </div>
      <FormError error={problem} />
      {confirming && chosen ? (
        <div className="shell-confirm" role="group" aria-label={t("members.transfer.title")}>
          <span>{t("members.transfer.confirm", { name: chosen.full_name })}</span>
          <button
            type="button"
            className="auth-primary"
            disabled={busy}
            onClick={() => void send()}
          >
            {t("members.transfer.yes")}
          </button>
          <button type="button" className="auth-link-button" onClick={() => setConfirming(false)}>
            {t("members.remove.cancel")}
          </button>
        </div>
      ) : (
        <button type="submit" className="auth-primary" disabled={busy}>
          {t("members.transfer.submit")}
        </button>
      )}
    </form>
  );
}
