import { useCallback } from "react";
import { Link, useParams } from "react-router";
import { languagesApi } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { LoadError, useLoad } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { LOCALES, Sheet } from "@menuly/translations";
import { useRestaurant } from "./RestaurantRoute";

// The translations an Owner or Manager writes, one picked language at a time (D-202). The
// route needs `translation.approve` (route table).
export function TranslationRoute() {
  const t = useT();
  const { id: rid } = useRestaurant();
  const { locale: param = "" } = useParams();
  const { client } = useAuth();
  const fetcher = useCallback(() => languagesApi(client, "restaurant", rid).list(), [client, rid]);
  const { state: load, retry } = useLoad(fetcher);
  const locale = LOCALES.find((l) => l === param);
  const picked =
    load.status === "ready"
      ? LOCALES.filter((l) => load.data.languages.some((x) => x.locale === l && x.enabled))
      : [];
  return (
    <>
      <p>
        <Link to={`/r/${rid}/languages`}>{t("translation.back")}</Link>
      </p>
      <h1>{t("translation.title")}</h1>
      <nav aria-label={t("vocabulary.language")} className="shell-filters">
        {picked.map((l) => (
          <Link
            key={l}
            to={`/r/${rid}/translations/${l}`}
            aria-current={l === locale ? "page" : undefined}
          >
            {t(`language.name.${l}`)}
          </Link>
        ))}
      </nav>
      {load.status === "loading" ? (
        <p role="status">{t("common.loading")}</p>
      ) : load.status === "error" ? (
        <LoadError message="translation.load_failed" onRetry={retry} />
      ) : !locale || !picked.includes(locale) ? (
        <>
          <p>{t("send_menu.pick_languages")}</p>
          <Link to={`/r/${rid}/languages`}>{t("send_menu.pick_link")}</Link>
        </>
      ) : (
        <Sheet
          key={`${rid}-${locale}`}
          api="restaurant"
          rid={rid}
          locale={locale}
          onboarding={undefined}
        />
      )}
    </>
  );
}
