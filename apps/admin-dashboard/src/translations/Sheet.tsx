import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import type { TranslationLocale } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useSession } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { FILTERS, baseText, isComplete, keyOf, matches, sameText } from "./rows";
import type { Filter } from "./rows";
import { SendDialog } from "./SendDialog";
import { SheetRow } from "./SheetRow";
import type { RowAction } from "./SheetRow";
import { BATCH_LIMIT, translationsApi } from "./translationsApi";
import type { BatchAction, SheetRowData, TranslationText } from "./translationsApi";

export const LOCALES: TranslationLocale[] = ["kn", "hi", "ta"];

const CONFLICTS: Record<string, MessageKey> = {
  source_changed: "translation.conflict.source",
  version_conflict: "translation.conflict.row",
  content_changed: "translation.conflict.row",
  translation_state: "translation.conflict.row",
  translation_open: "translation.conflict.row",
  translation_not_checked: "translation.conflict.row",
  language_not_menuly: "translation.conflict.language",
  language_not_restaurant: "translation.conflict.language",
  in_open_review: "translation.conflict.row",
};

type Failure = {
  status: number;
  code: string | undefined;
  errors: Record<string, string> | undefined;
};
type Notice = { kind: "ok" | "error"; message: MessageKey } | null;
type FieldErrors = Record<string, Record<string, string>>;

// A click on a link of this app is stopped, after asking, while something typed is unsaved.
function useLeaveGuard(dirty: boolean, question: string) {
  useEffect(() => {
    if (!dirty) return;
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    const click = (event: MouseEvent) => {
      if (event.defaultPrevented || event.button !== 0) return;
      const link = (event.target as Element).closest("a[href]");
      if (!link || window.confirm(question)) return;
      event.preventDefault();
      event.stopPropagation();
    };
    window.addEventListener("beforeunload", unload);
    document.addEventListener("click", click, true);
    return () => {
      window.removeEventListener("beforeunload", unload);
      document.removeEventListener("click", click, true);
    };
  }, [dirty, question]);
}

// The translation sheet of one restaurant in one language: the English beside what is typed,
// with its check, approval and send (D-64, D-112, D-113).
export function Sheet({ rid, locale }: { rid: string; locale: TranslationLocale }) {
  const t = useT();
  const { client } = useAuth();
  const { session } = useSession();
  const held = session.internal_capabilities;
  const fetcher = useCallback(
    () => translationsApi(client, rid, locale).sheet(),
    [client, rid, locale],
  );
  const { state: load, reload, retry } = useLoad(fetcher);
  // What was typed and is not saved, by row; it outlives a reload of the sheet.
  const [typed, setTyped] = useState<Record<string, TranslationText>>({});
  const [errors, setErrors] = useState<FieldErrors>({});
  const [notice, setNotice] = useState<Notice>(null);
  const [filter, setFilter] = useState<Filter>("all");
  const [busy, setBusy] = useState(false);
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState<string | null>(null);

  const language = t(`language.name.${locale}`);
  const rows = load.status === "ready" ? load.data.rows : [];
  const valueOf = (row: SheetRowData) => typed[keyOf(row)] ?? baseText(row);
  const isDirty = (row: SheetRowData) => !sameText(valueOf(row), baseText(row));
  useLeaveGuard(rows.some(isDirty), t("translation.leave"));

  const forget = (key: string) =>
    setTyped((old) => Object.fromEntries(Object.entries(old).filter(([k]) => k !== key)));

  // What a refusal leaves on the screen. `sentRows` are the rows of a batch, in its order.
  function refused(failure: Failure, sentRows: SheetRowData[]): MessageKey | null {
    if (failure.status === 409) {
      reload();
      return CONFLICTS[failure.code ?? ""] ?? "translation.conflict.row";
    }
    if (failure.status === 422) {
      const next: FieldErrors = {};
      for (const [field, code] of Object.entries(failure.errors ?? {})) {
        const m = /^translations\[(\d+)\]\.?(.*)$/.exec(field);
        const row = m ? sentRows[Number(m[1])] : sentRows[0];
        if (!row) continue;
        next[keyOf(row)] = { ...next[keyOf(row)], [m ? (m[2] ?? "") : field]: code };
      }
      setErrors(next);
      return Object.keys(next).length > 0 ? null : "auth.error.generic";
    }
    return failure.status === 403 ? "item.error.forbidden" : "auth.error.generic";
  }

  async function run(
    call: () => Promise<{ ok: boolean } & Partial<Failure>>,
    sentRows: SheetRowData[],
    done: MessageKey,
    onOk?: () => void,
  ) {
    setNotice(null);
    setErrors({});
    setBusy(true);
    try {
      const result = await call();
      if (result.ok) {
        onOk?.();
        setNotice({ kind: "ok", message: done });
        reload();
        return;
      }
      const message = refused(result as Failure, sentRows);
      if (message) setNotice({ kind: "error", message });
    } catch {
      setNotice({ kind: "error", message: "auth.error.generic" });
    } finally {
      setBusy(false);
    }
  }

  const api = () => translationsApi(client, rid, locale);
  const entry = (row: SheetRowData) => ({
    id: row.open?.id ?? "",
    content_sha256: row.open?.content_sha256 ?? "",
  });
  const batch = (action: BatchAction, list: SheetRowData[], done: MessageKey) =>
    run(() => api().batch(action, list.map(entry)), list, done);

  function act(row: SheetRowData, action: RowAction) {
    const key = keyOf(row);
    if (action === "save") {
      const value = valueOf(row);
      void run(
        () =>
          api().save({
            subject_type: row.subject_type,
            ...(row.subject_id !== null ? { subject_id: row.subject_id } : {}),
            ...(row.label !== null ? { label: row.label } : {}),
            source_sha256: row.source_sha256,
            open_id: row.open?.id ?? null,
            version: row.open?.version ?? 0,
            ...value,
          }),
        [row],
        "translation.saved",
        () => forget(key),
      );
      return;
    }
    if (action === "confirm") {
      if (!row.live) return;
      const { id, content_sha256 } = row.live;
      void run(
        () => api().confirm({ id, content_sha256, source_sha256: row.source_sha256 }),
        [row],
        "translation.done",
        () => forget(key),
      );
      return;
    }
    void run(
      () => api().batch(action, [entry(row)]),
      [row],
      "translation.done",
      action === "discard" ? () => forget(key) : undefined,
    );
  }

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return <LoadError message="translation.load_failed" onRetry={retry} />;
  }
  const sheet = load.data;
  const menulyApproves = sheet.approver === "menuly_team";
  const abilities = {
    menulyApproves,
    canApprove: held.includes("translation.approve_menuly"),
    canApproveOwn: held.includes("restaurants.own_edit.approve"),
  };
  const ready = (states: string[]) =>
    rows
      .filter(
        (r) =>
          r.open &&
          states.includes(r.open.state) &&
          !r.open.source_changed &&
          isComplete(r) &&
          !isDirty(r),
      )
      .slice(0, BATCH_LIMIT);
  const toCheck = menulyApproves ? [] : ready(["draft"]);
  const toApprove = menulyApproves && abilities.canApprove ? ready(["draft", "checked"]) : [];
  const toSend =
    !menulyApproves && held.includes("review.request.send")
      ? rows.filter((r) => r.open?.state === "checked" && !isDirty(r)).slice(0, BATCH_LIMIT)
      : [];
  const shown = rows.filter((row) => matches(row, filter));

  async function send(title: string, assignee: string | null): Promise<MessageKey | null> {
    try {
      const result = await api().send(
        title,
        assignee,
        toSend.map((r) => r.open?.id ?? ""),
      );
      if (result.ok && result.data) {
        setSending(false);
        setSent(result.data.id);
        reload();
        return null;
      }
      if (result.status === 422) {
        // A row is no longer what the screen shows: read the sheet again.
        setSending(false);
        setNotice({ kind: "error", message: "translation.conflict.row" });
        reload();
        return null;
      }
      return refused(result, toSend) ?? "translation.conflict.row";
    } catch {
      return "auth.error.generic";
    }
  }

  return (
    <>
      <p>
        {t(menulyApproves ? "translation.approver.menuly" : "translation.approver.restaurant", {
          language,
        })}
      </p>
      {sheet.waiting_for_english > 0 ? (
        <p className="shell-notice">
          {t("translation.waiting_for_english", { n: String(sheet.waiting_for_english) })}
        </p>
      ) : null}
      {notice ? (
        <p
          role={notice.kind === "error" ? "alert" : "status"}
          className={notice.kind === "error" ? "auth-error" : undefined}
        >
          {t(notice.message)}
        </p>
      ) : null}
      {sent ? (
        <p role="status">
          {t("translation.send.done")}{" "}
          <Link to={`/restaurants/${rid}/reviews/${sent}`}>{t("translation.send.open")}</Link>
        </p>
      ) : null}
      {rows.length === 0 ? (
        <p>{t("translation.empty")}</p>
      ) : (
        <>
          <div className="shell-filters" role="group" aria-label={t("translation.filter")}>
            {FILTERS.map((name) => (
              <button
                key={name}
                type="button"
                className="auth-link-button"
                aria-pressed={filter === name}
                onClick={() => setFilter(name)}
              >
                {t(`translation.filter.${name}`, {
                  n: String(rows.filter((row) => matches(row, name)).length),
                })}
              </button>
            ))}
          </div>
          <div className="translation-actions">
            {toCheck.length > 0 ? (
              <button
                type="button"
                className="auth-primary"
                disabled={busy}
                onClick={() => void batch("check", toCheck, "translation.done")}
              >
                {t("translation.check_all", { n: String(toCheck.length) })}
              </button>
            ) : null}
            {toApprove.length > 0 ? (
              <button
                type="button"
                className="auth-primary"
                disabled={busy}
                onClick={() => void batch("approve", toApprove, "translation.done")}
              >
                {t("translation.approve_all", { n: String(toApprove.length) })}
              </button>
            ) : null}
            {toSend.length > 0 ? (
              <button
                type="button"
                className="auth-primary"
                disabled={busy}
                onClick={() => setSending(true)}
              >
                {t("translation.send", { n: String(toSend.length) })}
              </button>
            ) : null}
          </div>
          {sending ? (
            <SendDialog language={language} onSend={send} onClose={() => setSending(false)} />
          ) : null}
          {shown.length === 0 ? <p>{t("translation.filter.empty")}</p> : null}
          <ul className="review-list">
            {shown.map((row) => (
              <SheetRow
                key={keyOf(row)}
                row={row}
                locale={locale}
                language={language}
                value={valueOf(row)}
                dirty={isDirty(row)}
                errors={errors[keyOf(row)] ?? {}}
                busy={busy}
                abilities={abilities}
                onChange={(value) => setTyped((old) => ({ ...old, [keyOf(row)]: value }))}
                onAction={(action) => act(row, action)}
              />
            ))}
          </ul>
        </>
      )}
    </>
  );
}
