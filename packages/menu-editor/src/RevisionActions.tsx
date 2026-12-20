import { useId, useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import type { Outcome } from "@menuly/dashboard-shell";
import { EvidenceFields, emptyEvidence, evidenceErrorsFrom, toEvidence } from "@menuly/approvals";
import type { EvidenceErrors, EvidenceValue } from "@menuly/approvals";
import { menuApi } from "./menuApi";
import type { MenuApiKind, MenuItem } from "./menuApi";
import { useCan } from "./access";
import { useMembers } from "./useMembers";
import { CONFLICT_MESSAGE, PROBLEM_MESSAGE, RELOADING } from "./revisionErrors";

const MAX_COMMENT = 1000;

type Panel =
  "request_changes" | "request_changes_on_behalf" | "approve_on_behalf" | "external" | "return";

const DONE = {
  approve: "actions.done.approved",
  request_changes: "actions.done.changes_requested",
  external: "actions.done.external",
  send: "actions.done.sent",
  return: "actions.done.returned",
  withdraw: "actions.done.withdrawn",
} as const satisfies Record<string, MessageKey>;

// What the person may do with the item's open revision, by its state (D-11, D-12, D-101):
// the Owner or a Manager approves or requests changes in the app; the Menuly team does it on
// the restaurant's behalf or records an approval given outside the app, always with evidence,
// and sends an item in internal review to the Owner or returns it; either withdraws.
// `onDone` gets the message of what happened (the item is read again); `onConflict` is called
// when the item changed under the person.
export function RevisionActions({
  item,
  api,
  rid,
  onDone,
  onConflict,
}: {
  item: MenuItem;
  api: MenuApiKind;
  rid: string;
  onDone: (message: MessageKey) => void;
  onConflict: (message: MessageKey) => void;
}) {
  const t = useT();
  const id = useId();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const calls = menuApi(client, api, rid);
  const [panel, setPanel] = useState<Panel | null>(null);
  const [comment, setComment] = useState("");
  const [evidence, setEvidence] = useState<EvidenceValue>(emptyEvidence);
  const [approver, setApprover] = useState("");
  const [errors, setErrors] = useState<EvidenceErrors>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const members = useMembers(
    rid,
    api === "admin" &&
      (panel === "approve_on_behalf" ||
        panel === "request_changes_on_behalf" ||
        panel === "external"),
  );

  const draft = item.draft;
  if (draft === null) return null;
  const state = draft.state;
  const awaiting = state === "awaiting_approval";
  const restaurant = api === "restaurant";
  const may = {
    approve: restaurant && awaiting && can("approve"),
    onBehalf: !restaurant && awaiting && can("on_behalf"),
    external: !restaurant && awaiting && can("external"),
    send: !restaurant && state === "internal_review" && can("review"),
    withdraw: can("draft") && (!restaurant || state === "draft" || state === "changes_requested"),
  };
  const hash = draft.content_sha256;

  function open(next: Panel) {
    setPanel(next);
    setComment("");
    setEvidence(emptyEvidence);
    setApprover("");
    setErrors({});
    setProblem(null);
  }

  type Result = Outcome<unknown>;
  async function run(call: () => Promise<Result>, done: MessageKey) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await call();
      if (result.ok) {
        onDone(done);
      } else if (result.status === 409 && result.code && RELOADING.has(result.code)) {
        onConflict(CONFLICT_MESSAGE[result.code] ?? "item.error.version_conflict");
      } else if (result.status === 409 && result.code && CONFLICT_MESSAGE[result.code]) {
        setProblem(CONFLICT_MESSAGE[result.code] as MessageKey);
      } else if (result.status === 422) {
        const fields = evidenceErrorsFrom(result.errors ?? {});
        const named =
          (result.code && PROBLEM_MESSAGE[result.code]) ?? commentProblem(result.errors);
        setErrors(fields);
        if (named) setProblem(named);
        else if (Object.keys(fields).length === 0) setProblem("auth.error.generic");
      } else {
        setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  // The comment of a request for changes: 1 to 1,000 characters, checked again by the server.
  function checkedComment(): string | null {
    const text = comment.trim();
    if (text === "" || text.length > MAX_COMMENT) {
      setProblem(text === "" ? "item.error.comment_required" : "item.error.comment_invalid");
      return null;
    }
    return text;
  }

  function confirm() {
    setProblem(null);
    setErrors({});
    if (panel === "return") {
      const text = comment.trim();
      return void run(
        () => calls.returnRevision(draft?.revision_id ?? "", text === "" ? null : text),
        DONE.return,
      );
    }
    const text =
      panel === "request_changes" || panel === "request_changes_on_behalf" ? checkedComment() : "";
    if (text === null) return;
    if (panel === "request_changes") {
      return void run(
        () => calls.requestChanges(draft?.revision_id ?? "", hash, text),
        DONE.request_changes,
      );
    }
    const built = toEvidence(evidence, { withAgreedBy: panel !== "external" });
    if ("errors" in built) {
      setErrors(built.errors);
      if (panel === "external" && approver === "") setProblem("actions.approver.choose");
      return;
    }
    if (panel === "external" && approver === "") {
      setProblem("actions.approver.choose");
      return;
    }
    const rev = draft?.revision_id ?? "";
    if (panel === "approve_on_behalf") {
      return void run(() => calls.approveOnBehalf(rev, hash, built.evidence), DONE.approve);
    }
    if (panel === "request_changes_on_behalf") {
      return void run(
        () => calls.requestChangesOnBehalf(rev, hash, text, built.evidence),
        DONE.request_changes,
      );
    }
    return void run(
      () => calls.externalApproval(rev, hash, approver, built.evidence),
      DONE.external,
    );
  }

  const buttons = (
    <div className="menu-actions">
      {may.approve ? (
        <button
          type="button"
          className="auth-primary"
          disabled={busy}
          onClick={() =>
            void run(() => calls.approveRevision(draft.revision_id, hash), DONE.approve)
          }
        >
          {t("actions.approve")}
        </button>
      ) : null}
      {may.approve ? (
        <button
          type="button"
          className="auth-secondary"
          disabled={busy}
          onClick={() => open("request_changes")}
        >
          {t("actions.request_changes")}
        </button>
      ) : null}
      {may.onBehalf ? (
        <button
          type="button"
          className="auth-primary"
          disabled={busy}
          onClick={() => open("approve_on_behalf")}
        >
          {t("actions.approve_on_behalf")}
        </button>
      ) : null}
      {may.onBehalf ? (
        <button
          type="button"
          className="auth-secondary"
          disabled={busy}
          onClick={() => open("request_changes_on_behalf")}
        >
          {t("actions.request_changes_on_behalf")}
        </button>
      ) : null}
      {may.external ? (
        <button
          type="button"
          className="auth-secondary"
          disabled={busy}
          onClick={() => open("external")}
        >
          {t("actions.external")}
        </button>
      ) : null}
      {may.send ? (
        <button
          type="button"
          className="auth-primary"
          disabled={busy}
          onClick={() => void run(() => calls.sendRevision(draft.revision_id), DONE.send)}
        >
          {t("actions.send")}
        </button>
      ) : null}
      {may.send ? (
        <button
          type="button"
          className="auth-secondary"
          disabled={busy}
          onClick={() => open("return")}
        >
          {t("actions.return")}
        </button>
      ) : null}
      {may.withdraw ? (
        <button
          type="button"
          className="auth-link-button"
          disabled={busy}
          onClick={() => void run(() => calls.withdrawRevision(draft.revision_id), DONE.withdraw)}
        >
          {t("actions.withdraw")}
        </button>
      ) : null}
    </div>
  );

  const withComment =
    panel === "request_changes" || panel === "request_changes_on_behalf" || panel === "return";
  const withEvidence =
    panel === "approve_on_behalf" || panel === "request_changes_on_behalf" || panel === "external";
  const active = members === null ? [] : members === "error" ? [] : members;

  return (
    <section className="menu-revision-actions" aria-label={t("actions.title")}>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {buttons}
      {panel ? (
        <div className="shell-panel">
          {withComment ? (
            <div className="auth-field">
              <label htmlFor={`${id}-comment`}>
                {t(panel === "return" ? "actions.comment_optional" : "actions.comment")}
              </label>
              <textarea
                id={`${id}-comment`}
                rows={3}
                value={comment}
                onChange={(e) => setComment(e.target.value)}
              />
            </div>
          ) : null}
          {panel === "external" ? (
            <div className="auth-field">
              <label htmlFor={`${id}-approver`}>{t("actions.approver")}</label>
              <select
                id={`${id}-approver`}
                value={approver}
                onChange={(e) => setApprover(e.target.value)}
              >
                <option value="">{t("actions.approver.choose")}</option>
                {active
                  .filter(
                    (m) => m.status === "active" && (m.role === "owner" || m.role === "manager"),
                  )
                  .map((m) => (
                    <option key={m.user_id} value={m.user_id}>
                      {`${m.full_name} (${m.email})`}
                    </option>
                  ))}
              </select>
            </div>
          ) : null}
          {withEvidence && members === "error" ? (
            <p role="alert" className="auth-error">
              {t("actions.members_failed")}
            </p>
          ) : null}
          {withEvidence ? (
            <EvidenceFields
              value={evidence}
              onChange={setEvidence}
              members={active}
              withAgreedBy={panel !== "external"}
              errors={errors}
            />
          ) : null}
          <div className="menu-actions">
            <button type="button" className="auth-primary" disabled={busy} onClick={confirm}>
              {t("actions.confirm")}
            </button>
            <button type="button" className="auth-link-button" onClick={() => setPanel(null)}>
              {t("actions.cancel")}
            </button>
          </div>
        </div>
      ) : null}
    </section>
  );
}

function commentProblem(errors: Record<string, string> | undefined): MessageKey | undefined {
  const code = errors?.["comment"];
  return code ? PROBLEM_MESSAGE[code] : undefined;
}
