import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import type { ApiClient, components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { outcome } from "@menuly/dashboard-shell";
import { OWN_NAMES, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { languagesApi } from "./approvalsApi";
import type { ReviewApiKind } from "./approvalsApi";

type Language = components["schemas"]["Language"];
type Load =
  { status: "loading" } | { status: "error" } | { status: "ready"; languages: Language[] };

const COUNTS: { field: "waiting" | "outdated" | "missing"; message: MessageKey }[] = [
  { field: "waiting", message: "languages.count.waiting" },
  { field: "outdated", message: "languages.count.outdated" },
  { field: "missing", message: "languages.count.missing" },
];

// The translation languages with their progress. `sheetPath` gives the route of a language's
// translation sheet, for a person who may write in it.
export function LanguagesScreen({
  api,
  rid,
  sheetPath,
  mayPick = false,
  change,
}: {
  api: ReviewApiKind;
  rid: string;
  sheetPath?: ((locale: Language["locale"]) => string) | undefined;
  // The person picks which languages the menu shows.
  mayPick?: boolean;
  // The team's change request: the client that names it, and what to show of it.
  change?: { client: ApiClient; locked: boolean; bar: ReactNode } | undefined;
}) {
  const t = useT();
  const { client } = useAuth();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let current = true;
    languagesApi(client, api, rid)
      .list()
      .then(
        (result) => {
          if (!current) return;
          setLoad(
            result.ok && result.data
              ? { status: "ready", languages: result.data.languages }
              : { status: "error" },
          );
        },
        () => {
          if (current) setLoad({ status: "error" });
        },
      );
    return () => {
      current = false;
    };
  }, [client, api, rid, tick]);

  const retry = useCallback(() => {
    setLoad({ status: "loading" });
    setTick((n) => n + 1);
  }, []);

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("languages.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  }
  if (load.languages.length === 0) return <p>{t("languages.empty")}</p>;
  return (
    <>
      {change?.bar}
      {mayPick ? (
        <Picker
          key={load.languages.map((l) => `${l.locale}${String(l.enabled)}`).join()}
          api={api}
          rid={rid}
          languages={load.languages}
          change={change}
          onReread={() => setTick((n) => n + 1)}
        />
      ) : null}
      <ul className="review-list">
        {load.languages.map((language) => {
          const { locale } = language;
          const name = t(`language.name.${locale}`);
          return (
            <li key={locale} className="review-list-item">
              <h2>
                {name}
                {/* In its own language the name is already in its own script. */}
                {OWN_NAMES[locale] === name ? null : (
                  <>
                    {" "}
                    <span lang={locale}>{OWN_NAMES[locale]}</span>
                  </>
                )}
              </h2>
              {language.total === 0 ? (
                <span>{t("languages.count.nothing")}</span>
              ) : (
                <>
                  <span>
                    {t("languages.count.approved", {
                      n: String(language.approved),
                      total: String(language.total),
                    })}
                  </span>
                  {COUNTS.filter((c) => language[c.field] > 0).map((c) => (
                    <span key={c.field}>{t(c.message, { n: String(language[c.field]) })}</span>
                  ))}
                </>
              )}
              {/* The restaurant writes only in the languages its menu shows. */}
              {sheetPath && (api === "admin" || language.enabled) ? (
                <Link to={sheetPath(locale)}>{t("languages.open", { language: name })}</Link>
              ) : null}
            </li>
          );
        })}
      </ul>
    </>
  );
}

// Which languages the menu shows. English is always one of them.
function Picker({
  api,
  rid,
  languages,
  change,
  onReread,
}: {
  api: ReviewApiKind;
  rid: string;
  languages: Language[];
  change: { client: ApiClient; locked: boolean } | undefined;
  onReread: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const from = ["en", ...languages.filter((l) => l.enabled).map((l) => l.locale)];
  const [picked, setPicked] = useState(() =>
    languages.filter((l) => l.enabled).map((l) => l.locale),
  );
  const [note, setNote] = useState<{ key: MessageKey; ok: boolean } | null>(null);
  const [busy, setBusy] = useState(false);

  async function save() {
    setBusy(true);
    setNote(null);
    const send = change?.client ?? client;
    const init = { params: { path: { rid } }, body: { enabled: ["en", ...picked], from } };
    try {
      const result = outcome(
        api === "admin"
          ? await send.PUT("/api/admin/restaurants/{rid}/languages", init)
          : await send.PUT("/api/restaurants/{rid}/languages", init),
      );
      if (result.ok) {
        setNote({ key: "languages.saved", ok: true });
        onReread();
      } else if (result.status === 409 && result.code === "version_conflict") {
        setNote({ key: "languages.conflict", ok: false });
        onReread();
      } else {
        setNote({
          key: result.status === 403 ? "item.error.forbidden" : "auth.error.generic",
          ok: false,
        });
      }
    } catch {
      setNote({ key: "auth.error.generic", ok: false });
    } finally {
      setBusy(false);
    }
  }

  return (
    <fieldset className="menu-prices" disabled={change?.locked ?? false}>
      <legend>{t("languages.pick")}</legend>
      <label className="menu-choice">
        <input type="checkbox" checked disabled readOnly />
        {t("languages.english")}
      </label>
      {languages.map(({ locale }) => (
        <label key={locale} className="menu-choice">
          <input
            type="checkbox"
            checked={picked.includes(locale)}
            onChange={(e) =>
              setPicked((p) => (e.target.checked ? [...p, locale] : p.filter((l) => l !== locale)))
            }
          />
          {t(`language.name.${locale}`)}
        </label>
      ))}
      {note ? (
        <p role={note.ok ? "status" : "alert"} className={note.ok ? "shell-ok" : "auth-error"}>
          {t(note.key)}
        </p>
      ) : null}
      <button type="button" className="auth-primary" disabled={busy} onClick={() => void save()}>
        {t("languages.save")}
      </button>
    </fieldset>
  );
}
