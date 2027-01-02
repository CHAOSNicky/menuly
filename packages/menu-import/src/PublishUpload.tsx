import { useCallback, useState } from "react";
import { Link } from "react-router";
import { languagesApi } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { brandingBase, ShownMenu } from "@menuly/branding";
import { LoadError, outcome, useLoad, useReadOnly } from "@menuly/dashboard-shell";
import type { Outcome } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import type { MessageKey, Vars } from "@menuly/i18n";
import { MenuState } from "@menuly/publishing";
import { fieldKey } from "./codes";
import { nameOf } from "./draft";
import { importApi } from "./importApi";
import type { Applied, ImportRow, MenuImport, Preview } from "./importApi";
import "./import.css";

type Seen = {
  upload: MenuImport;
  // Absent when the server would not show it; `refused` says why.
  preview: Preview | undefined;
  refused: Problem | undefined;
  // A menu the team sent waits for the restaurant's approval.
  waiting: boolean;
  // The names of the menu's hidden sections, in small letters.
  hidden: Set<string>;
};

type Problem = { key: MessageKey; vars?: Vars };

const REFUSALS: Record<string, MessageKey> = {
  nothing_to_add: "menuImport.add.nothing",
  import_translating: "menuImport.translating",
  import_closed: "menuImport.closed",
  version_conflict: "menuImport.conflict",
  content_changed: "menu_approval.changed",
};

// The words for a refused look or adding. A field error names its row: "rows.<id>.<field>".
function problemOf(
  result: Outcome<unknown>,
  rows: ImportRow[],
  t: (key: MessageKey) => string,
): Problem {
  const [field, code] = Object.entries(result.errors ?? {})[0] ?? ["", ""];
  const row = rows.find((r) => field.startsWith(`rows.${r.id}.`));
  if (row) {
    return {
      key: "menuImport.add.refused",
      vars: { name: nameOf(row) || t("menuImport.no_name"), reason: t(fieldKey(code)) },
    };
  }
  return { key: REFUSALS[result.code ?? ""] ?? "auth.error.generic" };
}

// The menu as diners will see it with the upload added, what stays out, the tick on diet
// details and the one button (D-116, D-117, D-202). On a live menu adding publishes.
export function PublishUpload({
  rid,
  mid,
  base,
  publicUrl,
}: {
  rid: string;
  mid: string;
  base: string;
  publicUrl: string;
}) {
  const t = useT();
  const { client } = useAuth();
  const readOnly = useReadOnly();
  const fetcher = useCallback(async (): Promise<Outcome<Seen>> => {
    const api = importApi(client, "restaurant", rid);
    const reading = client
      .GET("/api/restaurants/{rid}/menu", { params: { path: { rid } } })
      .then(outcome);
    // One after the other: the details beside the tick are never older than the token. Newer
    // ones are refused with it (D-117).
    const preview = await api.preview(mid);
    const [upload, menu] = await Promise.all([api.read(mid), reading]);
    if (!upload.ok || !upload.data) return { ...upload, data: undefined };
    return {
      ...upload,
      data: {
        upload: upload.data,
        preview: preview.ok ? preview.data : undefined,
        refused: preview.ok ? undefined : problemOf(preview, upload.data.rows, t),
        waiting: menu.data?.onboarding === "waiting",
        hidden: new Set(
          menu.data?.categories
            .filter((c) => c.visibility === "hidden")
            .map((c) => c.name.toLowerCase()),
        ),
      },
    };
  }, [client, rid, mid, t]);
  const { state, retry } = useLoad(fetcher);
  // The token of the menu that is on the screen; only that one can be added.
  const [drawn, setDrawn] = useState<string | null>(null);
  // The token the tick was given for: a changed menu needs a new tick.
  const [ticked, setTicked] = useState<string | null>(null);
  const [problem, setProblem] = useState<Problem | null>(null);
  const [busy, setBusy] = useState(false);
  const [added, setAdded] = useState<{ result: Applied; live: boolean } | null>(null);

  const back = (
    <p>
      <Link to={`${base}/import/${mid}`}>{t("menuImport.publish.back")}</Link>
    </p>
  );
  const heading = <h1>{t("menuImport.publish.title")}</h1>;

  if (added) {
    return (
      <>
        {heading}
        <Done rid={rid} base={base} publicUrl={publicUrl} {...added} />
      </>
    );
  }
  if (state.status !== "ready") {
    return (
      <>
        {back}
        {heading}
        {problem ? (
          <p role="alert" className="auth-error">
            {t(problem.key, problem.vars)}
          </p>
        ) : null}
        {state.status === "loading" ? (
          <p role="status">{t("common.loading")}</p>
        ) : (
          <LoadError message="menuImport.load_failed" onRetry={retry} />
        )}
      </>
    );
  }

  const { upload, preview, refused, waiting, hidden } = state.data;
  if (upload.state === "applied") {
    // Added before: by another person, or by a Publish whose answer was lost.
    return (
      <>
        {back}
        {heading}
        <p role="status">{t("menuImport.state.applied")}</p>
        <MenuState rid={rid} publicUrl={publicUrl} publishPath={`${base}/publish`} />
        <p>
          <Link to={`${base}/menu`}>{t("menuImport.add.see_menu")}</Link>
        </p>
      </>
    );
  }
  const said = problem ?? refused ?? null;
  const out = new Set(preview?.not_added.map((n) => n.row_id));
  const rows = new Map(upload.rows.map((r) => [r.id, r]));
  const named = (id: string) => {
    const row = rows.get(id);
    return (row && nameOf(row)) || t("menuImport.no_name");
  };
  const accepted = upload.rows.filter((r) => r.review_state === "accepted" && !out.has(r.id));
  const detailed = accepted.filter((r) => r.kind === "item" && r.dietary);
  const doubles = accepted.filter((r) => r.flags.includes("possible_double") || r.double_of);
  // A section of the upload joins the menu's section of the same name, hidden or not.
  const unseen = accepted.filter((r) => {
    const section = rows.get(r.parent_row_id ?? "");
    return section !== undefined && hidden.has(nameOf(section).toLowerCase());
  });
  const seen = preview?.seen_sha256;
  const needsTick = detailed.length > 0;

  async function publish(seen: string, live: boolean) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await importApi(client, "restaurant", rid).publish(mid, seen, needsTick);
      if (result.ok && result.data) {
        setAdded({ result: result.data, live });
        return;
      }
      if (result.code === "import_closed") {
        // The upload read again says whether it was added or discarded.
        setDrawn(null);
        retry();
        return;
      }
      setProblem(problemOf(result, upload.rows, t));
      if (result.code === "content_changed") {
        // The old menu goes at once; a read that fails leaves none to show.
        setDrawn(null);
        setTicked(null);
        retry();
      }
    } catch {
      setProblem({ key: "auth.error.generic" });
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {back}
      {heading}
      {said ? (
        <p role="alert" className="auth-error">
          {t(said.key, said.vars)}
        </p>
      ) : null}
      {waiting ? (
        <>
          <p>{t("menuImport.publish.approval_waiting")}</p>
          <p>
            <Link to={`${base}/menu/approve`}>{t("menu_approval.title")}</Link>
          </p>
        </>
      ) : null}
      {preview ? (
        <>
          <ShownMenu
            key={preview.seen_sha256}
            menu={preview.menu}
            base={brandingBase("restaurant", rid)}
            onDrawn={() => setDrawn(preview.seen_sha256)}
          />
          {preview.not_added.length > 0 || preview.translations_not_added > 0 ? (
            <section aria-labelledby="import-out">
              <h2 id="import-out">{t("menuImport.publish.left_out")}</h2>
              <ul>
                {preview.not_added.map((n) => (
                  <li key={n.row_id}>
                    {`${named(n.row_id)}: ${t(`menuImport.add.reason.${n.reason}`)}`}
                  </li>
                ))}
              </ul>
              {preview.translations_not_added > 0 ? (
                <p>
                  {t("menuImport.add.translations_left", {
                    count: String(preview.translations_not_added),
                  })}
                </p>
              ) : null}
            </section>
          ) : null}
          {unseen.length > 0 ? (
            <section aria-labelledby="import-hidden">
              <h2 id="import-hidden">{t("menuImport.publish.hidden")}</h2>
              <ul>
                {unseen.map((r) => (
                  <li key={r.id}>{`${named(r.parent_row_id ?? "")}: ${nameOf(r)}`}</li>
                ))}
              </ul>
            </section>
          ) : null}
          {doubles.length > 0 ? (
            <section aria-labelledby="import-doubles">
              <h2 id="import-doubles">{t("menuImport.publish.doubles")}</h2>
              <ul>
                {doubles.map((r) => (
                  <li key={r.id}>
                    {`${nameOf(r)}: ${
                      r.double_of
                        ? t("menuImport.double", { name: r.double_of.name })
                        : t("menuImport.flag.possible_double")
                    }`}
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          {needsTick ? (
            <section aria-labelledby="import-details">
              <h2 id="import-details">{t("menuImport.publish.details")}</h2>
              <ul>
                {detailed.map((r) => (
                  <li key={r.id}>
                    <strong className="import-name">{nameOf(r)}</strong> <Details row={r} />
                  </li>
                ))}
              </ul>
              {readOnly ? null : (
                <label className="import-choice">
                  <input
                    type="checkbox"
                    checked={ticked === seen}
                    onChange={(e) => setTicked(e.target.checked ? (seen ?? null) : null)}
                  />
                  {t("dietary.tick")}
                </label>
              )}
            </section>
          ) : null}
          {readOnly ? null : (
            <div className="import-add">
              <p>
                {t(
                  preview.live ? "menuImport.publish.live_intro" : "menuImport.publish.draft_intro",
                )}
              </p>
              <button
                type="button"
                className="auth-primary"
                // Only what was shown, with its details confirmed, can be added.
                disabled={busy || drawn !== seen || (needsTick && ticked !== seen)}
                onClick={() => void publish(preview.seen_sha256, preview.live)}
              >
                {t(preview.live ? "publishing.publish.button" : "menuImport.add.title")}
              </button>
            </div>
          )}
        </>
      ) : null}
    </>
  );
}

// What a row says about diet and allergens, in words.
function Details({ row }: { row: ImportRow }) {
  const t = useT();
  const d = row.dietary;
  if (!d) return null;
  const parts = [
    d.dietary_class ? t(`dietary.${d.dietary_class}`) : null,
    d.jain_friendly ? t("item.jain") : null,
    d.vegan ? t("item.vegan") : null,
    d.allergen_state === "contains"
      ? `${t("allergen.title")}: ${d.allergen_codes.map((c) => t(`allergen.${c}`)).join(", ")}`
      : t(`allergen.state.${d.allergen_state}`),
  ];
  return <span>{parts.filter(Boolean).join(" · ")}</span>;
}

function Done({
  rid,
  base,
  publicUrl,
  result,
  live,
}: {
  rid: string;
  base: string;
  publicUrl: string;
  result: Applied;
  live: boolean;
}) {
  const t = useT();
  const { client } = useAuth();
  // The button is gone, so the focus goes to what happened.
  const takeFocus = useCallback((element: HTMLDivElement | null) => element?.focus(), []);
  const read = useCallback(() => languagesApi(client, "restaurant", rid).list(), [client, rid]);
  const languages = useLoad(read);
  const missing =
    languages.state.status === "ready"
      ? languages.state.data.languages.filter((l) => l.enabled && l.total > l.approved)
      : [];
  return (
    <div tabIndex={-1} ref={takeFocus}>
      <p role="status">
        {t("menuImport.add.done", {
          dishes: String(result.dishes),
          sections: String(result.sections),
          translations: String(result.translations),
        })}
      </p>
      {live ? (
        <MenuState rid={rid} publicUrl={publicUrl} publishPath={`${base}/publish`} />
      ) : (
        <p>
          <Link to={`${base}/publish`}>{t("menuImport.publish.then_publish")}</Link>
        </p>
      )}
      {missing.length > 0 ? (
        <section aria-labelledby="import-missing">
          <h2 id="import-missing">{t("menuImport.publish.missing")}</h2>
          <ul>
            {missing.map((l) => (
              <li key={l.locale}>
                <Link to={`${base}/translations/${l.locale}`}>
                  {t("menuImport.publish.missing_in", {
                    language: t(`language.name.${l.locale}`),
                    count: String(l.total - l.approved),
                  })}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      <p>
        <Link to={`${base}/menu`}>{t("menuImport.add.see_menu")}</Link>
      </p>
    </div>
  );
}
