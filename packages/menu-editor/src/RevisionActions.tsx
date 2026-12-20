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
import { attributesChanged } from "./dietary";
import { useMembers } from "./useMembers";
import { CONFLICT_MESSAGE, PROBLEM_MESSAGE, RELOADING } from "./revisionErrors";

const MAX_COMMENT = 1000;

type Panel =
  | "request_changes"
  | "request_changes_on_behalf"
  | "approve_on_behalf"
  | "external"
  | "return"
  | "withdraw";

const DONE = {
  approve: "actions.done.approved",
  request_changes: "actions.done.changes_requested",
  external: "actions.done.external",
  send: "actions.done.sent",
  return: "actions.done.returned",
  withdraw: "actions.done.withdrawn",
  internalReview: "actions.done.internal_review",
} as const satisfies Record<string, MessageKey>;

// What the person may do with the item's open revision, by its state (D-11, D-12, D-101):
// the Owner or a Manager approves or requests changes in the app; the Menuly team does it on
// the restaurant's behalf or records an approval given outside the app, always with evidence,
// moves a draft to internal review, sends an item in internal review to the Owner or returns
// it; either withdraws, after a confirmation. `onDone` gets the message of what happened (the
// item is read again); `onConflict` is called when the item changed under the person. `dirty`
// says the form beside it has changes that are not saved.
export function RevisionActions({
  item,
  api,
  rid,
  onDone,
  onConflict,
  dirty = false,
}: {
  item: MenuItem;
  api: MenuApiKind;
  rid: string;
  onDone: (message: MessageKey) => void;
  onConflict: (message: MessageKey) => void;
  dirty?: boolean;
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
  const [commentError, setCommentError] = useState<MessageKey | null>(null);
  const [approverError, setApproverError] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const withEvidence =
    panel === "approve_on_behalf" || panel === "request_changes_on_behalf" || panel === "external";
  const members = useMembers(rid, api === "admin" && withEvidence);

  const draft = item.draft;
  if (draft === null) return null;
  const rev = draft.revision_id;
  const state = draft.state;
  const awaiting = state === "awaiting_approval";
  const restaurant = api === "restaurant";
  const may = {
    approve: restaurant && awaiting && can("approve"),
    onBehalf: !restaurant && awaiting && can("on_behalf"),
    external: !restaurant && awaiting && can("external"),
    internalReview: !restaurant && state === "draft" && can("draft"),
    send: !restaurant && state === "internal_review" && can("review"),
    withdraw: can("draft") && (!restaurant || state === "draft" || state === "changes_requested"),
  };
  const hash = draft.content_sha256;
  // Approving Jain-friendly or Vegan content needs the dietary permission (D-16).
  const needsAttributes =
    attributesChanged(item.approved?.content, draft.content) && !can("dietary");

  function reset(next: Panel | null) {
    setPanel(next);
    setComment("");
    setEvidence(emptyEvidence);
    setApprover("");
    setErrors({});
    setProblem(null);
    setCommentError(null);
    setApproverError(null);
  }

  async function run(call: () => Promise<Outcome<unknown>>, done: MessageKey) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await call();
      if (result.ok) {
        onDone(done);
      } else if (result.status === 409) {
        const code = result.code ?? "";
        const message = CONFLICT_MESSAGE[code];
        // An answer that is not known is read as a change under the person: read it again.
        if (message === undefined || RELOADING.has(code)) {
          onConflict(message ?? "item.error.version_conflict");
        } else setProblem(message);
      } else if (result.status === 422) {
        const all = result.errors ?? {};
        const fields = evidenceErrorsFrom(all);
        const named =
          commentProblem(all) ?? (result.code ? PROBLEM_MESSAGE[result.code] : undefined);
        setErrors(fields);
        if (all["approver_user_id"]) setApproverError("evidence.error.agreed_by_invalid");
        if (named && (panel === "request_changes" || panel === "request_changes_on_behalf")) {
          setCommentError(named);
        } else if (named) setProblem(named);
        else if (Object.keys(fields).length === 0 && !all["approver_user_id"]) {
          setProblem("auth.error.generic");
        }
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
      setCommentError(text === "" ? "item.error.comment_required" : "item.error.comment_invalid");
      return null;
    }
    return text;
  }

  function confirm() {
    setProblem(null);
    setErrors({});
    setCommentError(null);
    setApproverError(null);
    if (panel === "withdraw") return void run(() => calls.withdrawRevision(rev), DONE.withdraw);
    if (panel === "return") {
      const text = comment.trim();
      return void run(() => calls.returnRevision(rev, text === "" ? null : text), DONE.return);
    }
    const text =
      panel === "request_changes" || panel === "request_changes_on_behalf" ? checkedComment() : "";
    if (text === null) return;
    if (panel === "request_changes") {
      return void run(() => calls.requestChanges(rev, hash, text), DONE.request_changes);
    }
    const built = toEvidence(evidence, { withAgreedBy: panel !== "external" });
    if (panel === "external" && approver === "") setApproverError("actions.approver.choose");
    if ("errors" in built) {
      setErrors(built.errors);
      return;
    }
    if (panel === "external" && approver === "") return;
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

  const primary = (label: MessageKey, onClick: () => void, disabled = false) => (
    <button type="button" className="auth-primary" disabled={busy || disabled} onClick={onClick}>
      {t(label)}
    </button>
  );
  const secondary = (label: MessageKey, onClick: () => void, disabled = false) => (
    <button type="button" className="auth-secondary" disabled={busy || disabled} onClick={onClick}>
      {t(label)}
    </button>
  );

  const withComment =
    panel === "request_changes" || panel === "request_changes_on_behalf" || panel === "return";
  const active = Array.isArray(members) ? members : [];

  return (
    <section className="menu-revision-actions" aria-label={t("actions.title")}>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {needsAttributes && (may.approve || may.onBehalf) ? (
        <p className="auth-hint">{t("item.needs_dietary")}</p>
      ) : null}
      <div className="menu-actions">
        {may.approve
          ? primary(
              "actions.approve",
              () => void run(() => calls.approveRevision(rev, hash), DONE.approve),
              needsAttributes,
            )
          : null}
        {may.approve ? secondary("actions.request_changes", () => reset("request_changes")) : null}
        {may.onBehalf
          ? primary("actions.approve_on_behalf", () => reset("approve_on_behalf"), needsAttributes)
          : null}
        {may.onBehalf
          ? secondary("actions.request_changes_on_behalf", () => reset("request_changes_on_behalf"))
          : null}
        {may.external ? secondary("actions.external", () => reset("external")) : null}
        {may.internalReview
          ? secondary(
              "actions.internal_review",
              () => void run(() => calls.internalReview(rev, draft.version), DONE.internalReview),
              dirty,
            )
          : null}
        {may.send
          ? primary("actions.send", () => void run(() => calls.sendRevision(rev), DONE.send))
          : null}
        {may.send ? secondary("actions.return", () => reset("return")) : null}
        {may.withdraw ? (
          <button
            type="button"
            className="auth-link-button"
            disabled={busy}
            onClick={() => reset("withdraw")}
          >
            {t("actions.withdraw")}
          </button>
        ) : null}
      </div>
      {panel ? (
        <div className="shell-panel">
          {panel === "withdraw" ? <p>{t("actions.withdraw_warning")}</p> : null}
          {withComment ? (
            <div className="auth-field">
              <label htmlFor={`${id}-comment`}>
                {t(panel === "return" ? "actions.comment_optional" : "actions.comment")}
              </label>
              <textarea
                id={`${id}-comment`}
                rows={3}
                value={comment}
                aria-invalid={commentError ? true : undefined}
                aria-describedby={commentError ? `${id}-comment-error` : undefined}
                onChange={(e) => setComment(e.target.value)}
              />
              {commentError ? (
                <p id={`${id}-comment-error`} className="auth-error auth-field-error">
                  {t(commentError)}
                </p>
              ) : null}
            </div>
          ) : null}
          {panel === "external" ? (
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
              {approverError ? (
                <p id={`${id}-approver-error`} className="auth-error auth-field-error">
                  {t(approverError)}
                </p>
              ) : null}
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
            {primary("actions.confirm", confirm)}
            <button type="button" className="auth-link-button" onClick={() => reset(null)}>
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
