import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import type { components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { languagesApi } from "./approvalsApi";
import type { ReviewApiKind } from "./approvalsApi";

type Language = components["schemas"]["Language"];
type Load =
  { status: "loading" } | { status: "error" } | { status: "ready"; languages: Language[] };

// Each language in its own script, the same in either UI language.
const OWN_NAMES: Record<Language["locale"], string> = { kn: "ಕನ್ನಡ", hi: "हिन्दी", ta: "தமிழ்" };

const COUNTS: { field: "waiting" | "outdated" | "missing"; message: MessageKey }[] = [
  { field: "waiting", message: "languages.count.waiting" },
  { field: "outdated", message: "languages.count.outdated" },
  { field: "missing", message: "languages.count.missing" },
];

// The translation languages with their progress. `sheetPath` gives the route of a language's
// translation sheet, for the team.
export function LanguagesScreen({
  api,
  rid,
  sheetPath,
}: {
  api: ReviewApiKind;
  rid: string;
  sheetPath?: ((locale: Language["locale"]) => string) | undefined;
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
      <ul className="review-list">
        {load.languages.map((language) => {
          const { locale } = language;
          const name = t(`language.name.${locale}`);
          return (
            <li key={locale} className="review-list-item">
              <h2>
                {name} <span lang={locale}>{OWN_NAMES[locale]}</span>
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
