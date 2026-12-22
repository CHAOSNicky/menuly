import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import type { components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { languagesApi } from "./approvalsApi";
import type { ReviewApiKind } from "./approvalsApi";

type Language = components["schemas"]["Language"];
type Approver = Language["approver"];
type Load =
  { status: "loading" } | { status: "error" } | { status: "ready"; languages: Language[] };
type Result = { kind: "ok" | "error"; message: MessageKey };

// Each language in its own script, the same in either UI language.
const OWN_NAMES: Record<Language["locale"], string> = { kn: "ಕನ್ನಡ", hi: "हिन्दी", ta: "தமிழ்" };

const COUNTS: { field: "waiting" | "outdated" | "missing"; message: MessageKey }[] = [
  { field: "waiting", message: "languages.count.waiting" },
  { field: "outdated", message: "languages.count.outdated" },
  { field: "missing", message: "languages.count.missing" },
];

// Who approves each translation language, with its progress (D-51). `sheetPath` gives the route
// of a language's translation sheet, for the team.
export function LanguagesScreen({
  api,
  rid,
  canSelect,
  sheetPath,
}: {
  api: ReviewApiKind;
  rid: string;
  canSelect: boolean;
  sheetPath?: ((locale: Language["locale"]) => string) | undefined;
}) {
  const t = useT();
  const { client } = useAuth();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [results, setResults] = useState<Partial<Record<Language["locale"], Result>>>({});
  // The choice being saved, shown until the server answers.
  const [saving, setSaving] = useState<{ locale: Language["locale"]; approver: Approver } | null>(
    null,
  );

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
          setSaving(null);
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

  async function select(language: Language, approver: Approver) {
    const { locale } = language;
    const say = (result: Result) => setResults((old) => ({ ...old, [locale]: result }));
    setResults((old) => ({ ...old, [locale]: undefined }));
    setSaving({ locale, approver });
    try {
      const result = await languagesApi(client, api, rid).setApprover(
        locale,
        approver,
        language.approver,
      );
      if (result.ok) {
        setLoad((old) =>
          old.status === "ready"
            ? {
                status: "ready",
                languages: old.languages.map((l) => (l.locale === locale ? { ...l, approver } : l)),
              }
            : old,
        );
        say({ kind: "ok", message: "languages.saved" });
        setSaving(null);
      } else if (result.status === 409) {
        say({ kind: "error", message: "languages.conflict" });
        setTick((n) => n + 1);
      } else {
        say({
          kind: "error",
          message: result.status === 403 ? "item.error.forbidden" : "languages.save_failed",
        });
        setSaving(null);
      }
    } catch {
      say({ kind: "error", message: "languages.save_failed" });
      setSaving(null);
    }
  }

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
      <p className="auth-hint">{t("languages.later_approvals")}</p>
      <ul className="review-list">
        {load.languages.map((language) => {
          const { locale } = language;
          const name = t(`language.name.${locale}`);
          const id = `approver-${locale}`;
          const result = results[locale];
          return (
            <li key={locale} className="review-list-item">
              <h2>
                {name} <span lang={locale}>{OWN_NAMES[locale]}</span>
              </h2>
              <div className="auth-field">
                <label htmlFor={id}>{t("languages.who_approves", { language: name })}</label>
                <select
                  id={id}
                  className="shell-select"
                  disabled={!canSelect || saving !== null}
                  value={saving?.locale === locale ? saving.approver : language.approver}
                  onChange={(e) => void select(language, e.target.value as Approver)}
                >
                  <option value="restaurant">
                    {t(
                      api === "admin"
                        ? "languages.approver.restaurant_team"
                        : "languages.approver.restaurant",
                    )}
                  </option>
                  <option value="menuly_team">{t("languages.approver.menuly")}</option>
                </select>
              </div>
              {result ? (
                <p
                  role={result.kind === "error" ? "alert" : "status"}
                  className={result.kind === "error" ? "auth-error" : undefined}
                >
                  {t(result.message)}
                </p>
              ) : null}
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
              {sheetPath ? (
                <Link to={sheetPath(locale)}>{t("languages.open", { language: name })}</Link>
              ) : null}
            </li>
          );
        })}
      </ul>
    </>
  );
}
