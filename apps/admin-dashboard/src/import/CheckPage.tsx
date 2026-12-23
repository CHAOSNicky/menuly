import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { AddResult, AddToMenu } from "./AddToMenu";
import type { Onboarding } from "./AddToMenu";
import { failureKey } from "./codes";
import { draftOf, editOf, nameOf, over } from "./draft";
import type { Typed } from "./draft";
import { importApi } from "./importApi";
import type { Applied, ImportRow, MenuImport, MenuLocale } from "./importApi";
import { PageView } from "./PageView";
import { RowEditor } from "./RowEditor";
import type { Problems } from "./RowEditor";
import "./import.css";

const POLL_MS = 2000;

export function CheckPage() {
  const { rid = "", mid = "" } = useParams();
  return <Check key={`${rid}/${mid}`} rid={rid} mid={mid} />;
}

// Sections first, each with its dishes; dishes without a section last.
function ordered(rows: ImportRow[]) {
  const sections = rows.filter((r) => r.kind === "category");
  const known = new Set(sections.map((s) => s.id));
  return [
    ...sections.map((section) => ({
      section,
      dishes: rows.filter((r) => r.parent_row_id === section.id),
    })),
    {
      section: null,
      dishes: rows.filter((r) => r.kind === "item" && !known.has(r.parent_row_id ?? "")),
    },
  ];
}

function Check({ rid, mid }: { rid: string; mid: string }) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(() => importApi(client, rid).read(mid), [client, rid, mid]);
  const { state, reload, retry } = useLoad<MenuImport>(fetcher);
  const [chosen, setChosen] = useState<string | null>(null);
  const [seq, setSeq] = useState(1);
  // What was typed and is not saved, by row; it outlives a reload.
  const [typed, setTyped] = useState<Record<string, Typed>>({});
  const [problems, setProblems] = useState<Problems>({});
  const [notice, setNotice] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const [added, setAdded] = useState<{ result: Applied; onboarding: Onboarding } | null>(null);
  const [estimate, setEstimate] = useState<{
    characters: Record<string, number>;
    waiting_for_english: number;
  } | null>(null);

  const data = state.status === "ready" ? state.data : null;
  const open = data !== null && data.state !== "discarded" && data.state !== "applied";
  const working =
    data !== null && (data.state === "uploaded" || data.state === "reading" || data.translating);
  useEffect(() => {
    if (!working) return;
    // Asked again only after the answer: a slow one would never arrive otherwise.
    const timer = setTimeout(reload, POLL_MS);
    return () => clearTimeout(timer);
  }, [working, reload, state]);

  // Changes when a row or the translating does, and the count is asked for again.
  const revision = data
    ? `${data.translating}/${data.rows.map((r) => `${r.id}:${r.version}`).join()}`
    : "";
  useEffect(() => {
    if (revision === "") return;
    let current = true;
    importApi(client, rid)
      .translationEstimate(mid)
      .then((r) => {
        if (current && r.ok && r.data) setEstimate(r.data);
      })
      .catch(() => undefined);
    return () => {
      current = false;
    };
  }, [client, rid, mid, revision]);

  if (state.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (state.status === "error") {
    return <LoadError message="menuImport.load_failed" onRetry={retry} />;
  }
  const upload = state.data;
  const groups = ordered(upload.rows);
  const inOrder = groups.flatMap((g) => (g.section ? [g.section, ...g.dishes] : g.dishes));
  const sections = groups.flatMap((g) =>
    g.section ? [{ id: g.section.id, name: nameOf(g.section) || t("menuImport.no_name") }] : [],
  );
  const row = inOrder.find((r) => r.id === chosen) ?? null;
  const done = upload.rows.filter((r) => r.review_state !== "pending").length;
  const drafts = upload.rows.some((r) => r.texts.some((x) => x.origin === "ai_draft"));
  const characters = Object.entries(estimate?.characters ?? {});
  const total = characters.reduce((sum, [, n]) => sum + n, 0);
  const failed = upload.pages.filter((p) => p.state === "failed");
  const unsaved = upload.rows.some(
    (r) => JSON.stringify(over(r, typed[r.id])) !== JSON.stringify(draftOf(r)),
  );

  function choose(next: ImportRow) {
    setChosen(next.id);
    setProblems({});
    setNotice(null);
    if (next.page !== null) setSeq(next.page);
  }

  const forget = (id: string) =>
    setTyped((old) => Object.fromEntries(Object.entries(old).filter(([k]) => k !== id)));

  async function call(
    run: () => Promise<{
      ok: boolean;
      status: number;
      code: string | undefined;
      errors: Record<string, string> | undefined;
    }>,
    onOk?: () => void,
    onStale?: () => void,
  ) {
    setNotice(null);
    setProblems({});
    setBusy(true);
    try {
      const result = await run();
      if (result.ok) {
        onOk?.();
        reload();
      } else if (result.status === 422 && Object.keys(result.errors ?? {}).length > 0) {
        setProblems(result.errors ?? {});
      } else if (result.status === 409) {
        if (result.code === "version_conflict") onStale?.();
        setNotice(
          result.code === "version_conflict"
            ? "menuImport.conflict"
            : result.code === "daily_page_limit"
              ? "menuImport.limit"
              : "menuImport.closed",
        );
        reload();
      } else {
        setNotice("auth.error.generic");
      }
    } catch {
      setNotice("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  function decide(target: ImportRow, decision: "accepted" | "rejected") {
    const mine = typed[target.id];
    const edit = editOf(target, over(target, mine), decision);
    if ("errors" in edit) {
      setProblems(edit.errors);
      return;
    }
    // What changed since they began is refused once, so that they look at it first.
    const body = { ...edit.body, version: mine?.seen ?? target.version };
    void call(
      () => importApi(client, rid).editRow(mid, target.id, body),
      () => {
        forget(target.id);
        const at = inOrder.findIndex((r) => r.id === target.id);
        const next = [...inOrder.slice(at + 1), ...inOrder.slice(0, at)].find(
          (r) => r.review_state === "pending",
        );
        if (next) choose(next);
      },
      () => {
        if (mine) setTyped((old) => ({ ...old, [target.id]: { ...mine, seen: null } }));
      },
    );
  }

  function add(kind: "category" | "item", section?: string) {
    void call(async () => {
      const result = await importApi(client, rid).addRow(mid, {
        kind,
        ...(section ? { category_row_id: section } : {}),
      });
      if (result.ok && result.data) setChosen(result.data.id);
      return result;
    });
  }

  const item = (r: ImportRow) => (
    <li key={r.id} className={r.kind === "category" ? "import-section" : "import-dish"}>
      <button
        type="button"
        className="import-row"
        aria-expanded={r.id === chosen}
        onClick={() => choose(r)}
      >
        <span className="import-name">{nameOf(r) || t("menuImport.no_name")}</span>
        {r.kind === "category" ? <span>{t("menuImport.section")}</span> : null}
        <span>{t(`menuImport.status.${r.review_state}`)}</span>
        {r.review_state === "pending" && r.flags.length > 0 ? (
          <span className="import-note">
            {r.flags.map((f) => t(`menuImport.flag.${f}`)).join(", ")}
          </span>
        ) : null}
      </button>
      {r.id === chosen && open ? (
        <RowEditor
          row={r}
          draft={over(r, typed[r.id])}
          ticked={upload.locales}
          sections={sections}
          problems={problems}
          busy={busy}
          onChange={(draft) =>
            setTyped((old) => {
              const before = old[r.id];
              // After a conflict the newest row is what they go on from.
              const keep = before !== undefined && before.seen !== null;
              return {
                ...old,
                [r.id]: {
                  base: keep ? before.base : r,
                  draft,
                  seen: keep ? before.seen : r.version,
                },
              };
            })
          }
          onAccept={() => decide(r, "accepted")}
          onReject={() => decide(r, "rejected")}
        />
      ) : null}
    </li>
  );

  const byHand = <Link to={`/restaurants/${rid}/menu`}>{t("menuImport.type_by_hand")}</Link>;

  return (
    <>
      <p>
        <Link to={`/restaurants/${rid}/import`}>{t("menuImport.title")}</Link>
      </p>
      <h1>{t(drafts ? "menuImport.step_translations" : "menuImport.step_read")}</h1>
      <p>
        {t(`menuImport.state.${upload.state}`)}.{" "}
        {t("menuImport.progress", { done: String(done), total: String(upload.rows.length) })}
      </p>
      {notice ? (
        <p role="alert" className="auth-error">
          {t(notice)}
        </p>
      ) : null}
      {upload.state === "uploaded" || upload.state === "reading" ? (
        <p role="status">{t("menuImport.reading")}</p>
      ) : null}
      {failed.length > 0 && open ? (
        <section className="import-failed">
          {failed.map((p) => (
            <p key={p.seq}>
              {t("menuImport.page_failed", {
                page: String(p.seq),
                reason: t(failureKey(p.error ?? "")),
              })}
            </p>
          ))}
          {upload.state === "ready" || upload.state === "failed" ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => void call(() => importApi(client, rid).retry(mid))}
            >
              {t("menuImport.retry_pages")}
            </button>
          ) : null}
          <p>{byHand}</p>
        </section>
      ) : null}
      {open && (total > 0 || upload.translating || upload.translation_error) ? (
        <section className="import-translate">
          {upload.translation_error ? (
            <p className="auth-error">
              {t("menuImport.translation_failed", {
                reason: t(failureKey(upload.translation_error)),
              })}
            </p>
          ) : null}
          {upload.translating ? (
            <p role="status">{t("menuImport.translating")}</p>
          ) : total > 0 ? (
            <>
              <ul>
                {characters.map(([locale, n]) => (
                  <li key={locale}>
                    {t("menuImport.characters_for", {
                      language: t(`language.name.${locale as MenuLocale}`),
                      characters: String(n),
                    })}
                  </li>
                ))}
              </ul>
              <button
                type="button"
                disabled={busy}
                onClick={() => void call(() => importApi(client, rid).translate(mid))}
              >
                {t("menuImport.translate", { characters: String(total) })}
              </button>
            </>
          ) : null}
        </section>
      ) : null}
      {estimate && estimate.waiting_for_english > 0 && open ? (
        <p>{t("menuImport.waiting", { count: String(estimate.waiting_for_english) })}</p>
      ) : null}
      {added ? (
        <AddResult
          rid={rid}
          result={added.result}
          onboarding={added.onboarding}
          rows={upload.rows}
        />
      ) : null}
      <div className="import-split">
        <PageView
          pages={upload.pages}
          seq={seq}
          box={row && row.page === seq ? row.box : null}
          onPage={setSeq}
        />
        <div>
          {upload.rows.length === 0 ? <p>{t("menuImport.empty")}</p> : null}
          <ul className="import-rows">
            {groups.flatMap((g) => [
              ...(g.section ? [item(g.section)] : []),
              ...g.dishes.map(item),
              ...(g.section && open
                ? [
                    <li key={`add-${g.section.id}`} className="import-dish">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => add("item", g.section.id)}
                      >
                        {t("menuImport.add_dish")}
                      </button>
                    </li>,
                  ]
                : []),
            ])}
          </ul>
          {upload.state === "ready" && !upload.translating && !added ? (
            <AddToMenu
              rid={rid}
              upload={upload}
              unsaved={unsaved}
              untranslated={total > 0}
              onAdded={(result, onboarding) => {
                setAdded({ result, onboarding });
                reload();
              }}
            />
          ) : null}
          {open ? (
            <div className="import-tools">
              <button type="button" disabled={busy} onClick={() => add("category")}>
                {t("menuImport.add_section")}
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  if (window.confirm(t("menuImport.discard_confirm"))) {
                    void call(() => importApi(client, rid).discard(mid));
                  }
                }}
              >
                {t("menuImport.discard")}
              </button>
            </div>
          ) : null}
        </div>
      </div>
    </>
  );
}
