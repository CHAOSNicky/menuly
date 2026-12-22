import { useCallback, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { approvalsApi } from "./approvalsApi";
import type { ReviewApiKind, ReviewDecision, ReviewRequest } from "./approvalsApi";
import { ExternalApproval } from "./ExternalApproval";
import type { ExternalResult } from "./ExternalApproval";
import { EvidenceFields } from "./EvidenceFields";
import { emptyEvidence, evidenceErrorsFrom, toEvidence } from "./evidence";
import type {
  FieldErrors as EvidenceErrors,
  EvidenceMember,
  EvidenceRequest,
  EvidenceValue,
} from "./evidence";
import { formatIst } from "./format";
import { RevisionDiff } from "./RevisionDiff";
import { TranslationDiff } from "./TranslationDiff";

const MAX_COMMENT = 1000;

type Load =
  | { status: "loading" }
  | { status: "error" }
  | { status: "not_found" }
  | { status: "ready"; request: ReviewRequest };

type Notice = { kind: "ok" | "error"; message: string } | null;

// What is decided, one per target: the items of a request, or the translations of a request
// with a language.
function entriesOf(request: ReviewRequest) {
  const { locale } = request;
  if (!locale) {
    return request.targets.map((target) => ({
      ...target,
      name: target.content.name_en,
      nameLang: undefined,
      note: `review.decision.${target.decision}`,
      body: (
        <RevisionDiff
          approved={target.approved?.content ?? null}
          revision={target.content}
          changedFields={target.changed_fields}
          entries={target.prices}
        />
      ),
    }));
  }
  return request.translations.map((target) => ({
    ...target,
    // An archived subject has no English left.
    name: target.source.name || target.text.name,
    nameLang: target.source.name ? "en" : locale,
    note:
      target.decision === "item_archived"
        ? "review.decision.subject_removed"
        : `review.decision.${target.decision}`,
    body: (
      <TranslationDiff
        source={target.source}
        live={target.live}
        proposed={target.text}
        locale={locale}
      />
    ),
  }));
}

// A review request: each item with its changes against what is approved, and, while the
// request is waiting, Approve, Request changes (with a comment) and Approve all. Every decision
// names the hash of the content that was shown; a 409 reads the request again and says which
// item changed. For the Menuly team (`api="admin"`) the decisions are made on the restaurant's
// behalf and carry the restaurant's agreement as evidence (D-101); it needs
// `restaurants.content.approve`. A request of translations is decided in the same way and needs
// the translation capability too; the team can also record an approval given outside the app.
export function ReviewScreen({
  api,
  rid,
  id,
  backTo,
  onLoaded,
}: {
  api: ReviewApiKind;
  rid: string;
  id: string;
  backTo: string;
  // Called with every read of the request, so a parent holds its latest state and version.
  onLoaded?: (request: ReviewRequest) => void;
}) {
  const t = useT();
  const { locale } = useLocale();
  const { client, state } = useAuth();
  const calls = useCallback(() => approvalsApi(client, api, rid), [client, api, rid]);
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [notice, setNotice] = useState<Notice>(null);
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState<string | null>(null);
  const [comment, setComment] = useState("");
  const [commentError, setCommentError] = useState<{ target: string; message: MessageKey } | null>(
    null,
  );
  // The team is recording an approval given outside the app: the other decisions are put away.
  const [recording, setRecording] = useState(false);
  const [evidence, setEvidence] = useState<EvidenceValue>(emptyEvidence);
  const [evidenceErrors, setEvidenceErrors] = useState<EvidenceErrors>({});
  const [members, setMembers] = useState<EvidenceMember[]>([]);
  const [membersFailed, setMembersFailed] = useState(false);
  const [membersTick, setMembersTick] = useState(0);
  const loaded = useRef(onLoaded);
  useEffect(() => {
    loaded.current = onLoaded;
  });
  const current = useRef<ReviewRequest | null>(null);

  const admin = api === "admin";
  const request = load.status === "ready" ? load.request : null;
  const translating = Boolean(request?.locale);
  const session = state.status === "signed_in" ? state.session : null;
  const internal = session?.internal_capabilities ?? [];
  const member = session?.memberships.find((m) => m.restaurant_id === rid)?.capabilities ?? [];
  let held: boolean;
  if (admin) {
    held = internal.includes(
      translating ? "restaurants.translation.approve" : "restaurants.content.approve",
    );
  } else held = !translating || member.includes("translation.approve");
  const sent = request?.state === "sent_to_owner";
  const deciding = sent && held && !recording;
  const records =
    admin && sent && translating && internal.includes("content.external_approval.record");
  const needsMembers = (admin && deciding) || records;

  useEffect(() => {
    let live = true;
    calls()
      .get(id)
      .then(
        (result) => {
          if (!live) return;
          if (result.ok && result.data) {
            current.current = result.data;
            setLoad({ status: "ready", request: result.data });
            loaded.current?.(result.data);
          } else setLoad({ status: result.status === 404 ? "not_found" : "error" });
        },
        () => {
          if (live) setLoad({ status: "error" });
        },
      );
    return () => {
      live = false;
    };
  }, [calls, id, tick]);

  useEffect(() => {
    if (!needsMembers) return;
    let live = true;
    client.GET("/api/admin/restaurants/{rid}/members", { params: { path: { rid } } }).then(
      (result) => {
        if (!live) return;
        if (result.data) setMembers(result.data.members);
        else setMembersFailed(true);
      },
      () => {
        if (live) setMembersFailed(true);
      },
    );
    return () => {
      live = false;
    };
  }, [client, rid, needsMembers, membersTick]);

  function retry() {
    setLoad({ status: "loading" });
    setTick((n) => n + 1);
  }

  // Reads the request again after a 409 and names the items whose content changed.
  async function reloadAfter(code: string) {
    const before = current.current;
    const result = await calls().get(id);
    if (!result.ok || !result.data) {
      setLoad({ status: result.status === 404 ? "not_found" : "error" });
      return;
    }
    const after = result.data;
    current.current = after;
    setLoad({ status: "ready", request: after });
    loaded.current?.(after);
    // The hash of a target is frozen at the send, so what changes under the person is a
    // decision: another Manager, the team or the item path decided the target first.
    const earlier = before ? entriesOf(before) : [];
    const decided = entriesOf(after)
      .filter((entry) => {
        const was = earlier.find((b) => b.target_id === entry.target_id);
        return was !== undefined && was.decision !== entry.decision;
      })
      .map((entry) => entry.name);
    let message: string;
    if (code === "review_closed") message = t("review.error.closed");
    else if (code === "own_edit" && after.locale) message = t("review.error.own_edit");
    else if (decided.length > 0) {
      message = t("review.error.target_decided", { items: decided.join(", ") });
    } else message = t("review.error.changed");
    setNotice({ kind: "error", message });
    setOpen(null);
  }

  async function decide(decisions: ReviewDecision[], done: MessageKey) {
    setNotice(null);
    setCommentError(null);
    setEvidenceErrors({});
    let body: ReturnType<typeof toEvidence> | undefined;
    if (admin) {
      body = toEvidence(evidence);
      if ("errors" in body) {
        setEvidenceErrors(body.errors);
        return;
      }
    }
    setBusy(true);
    try {
      const result = await calls().decide(
        id,
        decisions,
        body && "evidence" in body ? body.evidence : undefined,
      );
      if (result.ok) {
        setOpen(null);
        setComment("");
        setNotice({ kind: "ok", message: t(done) });
        setTick((n) => n + 1);
      } else if (result.status === 409) {
        await reloadAfter(result.code ?? "");
      } else if (result.status === 422) {
        const errors = result.errors ?? {};
        const fields = evidenceErrorsFrom(errors);
        let shown = Object.keys(fields).length > 0;
        setEvidenceErrors(fields);
        for (const [field, code] of Object.entries(errors)) {
          const m = /^decisions\[(\d+)\]\.comment$/.exec(field);
          const sent = m ? decisions[Number(m[1])] : undefined;
          if (sent) {
            setCommentError({
              target: sent.target_id,
              message:
                code === "comment_required"
                  ? "item.error.comment_required"
                  : "item.error.comment_invalid",
            });
            shown = true;
          } else if (/^decisions\[\d+\]\.target_id$/.test(field)) {
            await reloadAfter("target_unknown");
            shown = true;
          }
        }
        if (!shown) setNotice({ kind: "error", message: t("auth.error.generic") });
      } else {
        setNotice({
          kind: "error",
          message: t(result.status === 403 ? "item.error.forbidden" : "auth.error.generic"),
        });
      }
    } catch {
      setNotice({ kind: "error", message: t("auth.error.generic") });
    } finally {
      setBusy(false);
    }
  }

  // Records an approval given outside the app for every waiting translation.
  async function recordExternal(approver: string, proof: EvidenceRequest): Promise<ExternalResult> {
    setNotice(null);
    setBusy(true);
    try {
      const result = await calls().externalApproval(id, {
        approver_user_id: approver,
        evidence: proof,
        translations: (current.current?.translations ?? [])
          .filter((target) => target.decision === "pending")
          .map(({ target_id, content_sha256 }) => ({ target_id, content_sha256 })),
      });
      if (result.ok) {
        setNotice({ kind: "ok", message: t("review.external.done") });
        setTick((n) => n + 1);
      } else if (result.status === 409) {
        await reloadAfter(result.code ?? "");
      } else if (result.status === 422) {
        const fields = Object.keys(result.errors ?? {});
        if (fields.some((f) => f.startsWith("translations"))) await reloadAfter("target_unknown");
      } else {
        setNotice({
          kind: "error",
          message: t(result.status === 403 ? "item.error.forbidden" : "auth.error.generic"),
        });
      }
      return result;
    } catch {
      setNotice({ kind: "error", message: t("auth.error.generic") });
      return { ok: false, status: 0 };
    } finally {
      setBusy(false);
    }
  }

  function requestChanges(targetId: string, sha: string) {
    const text = comment.trim();
    if (text === "" || text.length > MAX_COMMENT) {
      setCommentError({
        target: targetId,
        message: text === "" ? "item.error.comment_required" : "item.error.comment_invalid",
      });
      return;
    }
    void decide(
      [{ target_id: targetId, decision: "changes_requested", content_sha256: sha, comment: text }],
      "actions.done.changes_requested",
    );
  }

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "not_found") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("review.not_found")}
        </p>
        <Link to={backTo}>{t("review.back")}</Link>
      </>
    );
  }
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("review.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  }

  const req = load.request;
  const entries = entriesOf(req);
  const pending = entries.filter((target) => target.decision === "pending");

  return (
    <div className="review-screen">
      <p>
        <Link to={backTo}>{t("review.back")}</Link>
      </p>
      <h1>{req.title}</h1>
      {req.locale ? (
        <p>{t("review.language", { language: t(`language.name.${req.locale}`) })}</p>
      ) : null}
      <p>
        <span className="menu-badge">{t(`review.state.${req.state}` as MessageKey)}</span>{" "}
        {req.sent_at ? (
          <span className="auth-hint">
            {t("review.sent", { date: formatIst(req.sent_at, locale, true) })}
          </span>
        ) : null}
      </p>
      <p>
        {t("review.summary", {
          pending: String(req.pending_count),
          total: String(req.target_count),
        })}
      </p>
      {notice ? (
        <p
          role={notice.kind === "error" ? "alert" : "status"}
          className={notice.kind === "error" ? "auth-error" : "shell-ok"}
        >
          {notice.message}
        </p>
      ) : null}
      {needsMembers && pending.length > 0 && membersFailed ? (
        <>
          <p role="alert" className="auth-error">
            {t("actions.members_failed")}
          </p>
          <button
            type="button"
            className="auth-link-button"
            onClick={() => {
              setMembersFailed(false);
              setMembersTick((n) => n + 1);
            }}
          >
            {t("common.retry")}
          </button>
        </>
      ) : null}
      {admin && deciding && pending.length > 0 ? (
        <EvidenceFields
          value={evidence}
          onChange={setEvidence}
          members={members}
          errors={evidenceErrors}
        />
      ) : null}
      {records && pending.length > 0 ? (
        <ExternalApproval
          open={recording}
          onOpen={setRecording}
          members={members}
          busy={busy}
          onRecord={recordExternal}
        />
      ) : null}
      {deciding && pending.length > 1 ? (
        <button
          type="button"
          className="auth-primary review-approve-all"
          disabled={busy}
          onClick={() =>
            void decide(
              pending.map((target) => ({
                target_id: target.target_id,
                decision: "approved" as const,
                content_sha256: target.content_sha256,
              })),
              "review.done.all",
            )
          }
        >
          {t("review.approve_all", { n: String(pending.length) })}
        </button>
      ) : null}
      <ul className="review-targets">
        {entries.map((target) => {
          const { name } = target;
          const isPending = target.decision === "pending";
          const panel = open === target.target_id;
          const error = commentError?.target === target.target_id ? commentError.message : null;
          return (
            <li key={target.target_id} className="menu-category">
              <h2 lang={target.nameLang}>{name}</h2>
              {target.body}
              {target.decision !== "pending" ? (
                <>
                  {/* The archived text is a sentence: it wraps, so it is no pill. */}
                  <p
                    className={
                      target.decision === "item_archived" || target.decision === "source_changed"
                        ? undefined
                        : "menu-badge"
                    }
                  >
                    {t(target.note as MessageKey)}
                  </p>
                  {target.comment ? (
                    <p className="menu-review-comment">
                      {t("review.decided_changes_comment", { comment: target.comment })}
                    </p>
                  ) : null}
                </>
              ) : null}
              {deciding && isPending ? (
                <div className="menu-actions">
                  <button
                    type="button"
                    className="auth-primary"
                    aria-label={t("review.approve_item", { name })}
                    disabled={busy}
                    onClick={() =>
                      void decide(
                        [
                          {
                            target_id: target.target_id,
                            decision: "approved",
                            content_sha256: target.content_sha256,
                          },
                        ],
                        "actions.done.approved",
                      )
                    }
                  >
                    {t("actions.approve")}
                  </button>
                  <button
                    type="button"
                    className="auth-secondary"
                    aria-label={t("review.request_item", { name })}
                    disabled={busy}
                    onClick={() => {
                      setOpen(panel ? null : target.target_id);
                      setComment("");
                      setCommentError(null);
                    }}
                  >
                    {t("actions.request_changes")}
                  </button>
                </div>
              ) : null}
              {deciding && isPending && panel ? (
                <div className="shell-panel">
                  <div className="auth-field">
                    <label htmlFor={`comment-${target.target_id}`}>
                      {t("review.comment_label", { name })}
                    </label>
                    <textarea
                      id={`comment-${target.target_id}`}
                      rows={3}
                      value={comment}
                      aria-invalid={error ? true : undefined}
                      aria-describedby={error ? `comment-${target.target_id}-error` : undefined}
                      onChange={(e) => setComment(e.target.value)}
                    />
                    {error ? (
                      <p
                        id={`comment-${target.target_id}-error`}
                        className="auth-error auth-field-error"
                      >
                        {t(error)}
                      </p>
                    ) : null}
                  </div>
                  <div className="shell-confirm">
                    <button
                      type="button"
                      className="auth-primary"
                      disabled={busy}
                      onClick={() => requestChanges(target.target_id, target.content_sha256)}
                    >
                      {t("actions.confirm")}
                    </button>
                    <button
                      type="button"
                      className="auth-link-button"
                      onClick={() => {
                        setOpen(null);
                        setCommentError(null);
                      }}
                    >
                      {t("actions.cancel")}
                    </button>
                  </div>
                </div>
              ) : null}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
