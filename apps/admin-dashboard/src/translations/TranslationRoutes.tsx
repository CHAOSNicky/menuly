import { Link, useParams } from "react-router";
import { LanguagesScreen } from "@menuly/approvals";
import { LOCALES, Sheet } from "./Sheet";
import { useSession } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";

// The translation screens of the Menuly team for one restaurant (T8a).
export function RestaurantLanguagesRoute() {
  const t = useT();
  const { rid = "" } = useParams();
  const { session } = useSession();
  return (
    <>
      <p>
        <Link to={`/restaurants/${rid}`}>{t("admin.detail.back_to_restaurant")}</Link>
      </p>
      <h1>{t("languages.title")}</h1>
      <LanguagesScreen
        key={rid}
        api="admin"
        rid={rid}
        canSelect={session.internal_capabilities.includes("restaurants.languages.select")}
        sheetPath={
          session.internal_capabilities.includes("translation.review")
            ? (locale) => `/restaurants/${rid}/translations/${locale}`
            : undefined
        }
      />
    </>
  );
}

// The translation sheet, one language at a time.
export function TranslationSheetRoute() {
  const t = useT();
  const { rid = "", locale: asked } = useParams();
  const locale = LOCALES.find((l) => l === asked);
  return (
    <>
      <p>
        <Link to={`/restaurants/${rid}/languages`}>{t("translation.back")}</Link>
      </p>
      <h1>{t("translation.title")}</h1>
      <nav aria-label={t("vocabulary.language")} className="shell-filters">
        {LOCALES.map((l) => (
          <Link
            key={l}
            to={`/restaurants/${rid}/translations/${l}`}
            aria-current={l === locale ? "page" : undefined}
          >
            {t(`language.name.${l}`)}
          </Link>
        ))}
      </nav>
      {locale ? (
        <Sheet key={`${rid}-${locale}`} rid={rid} locale={locale} />
      ) : (
        <p role="alert" className="auth-error">
          {t("translation.load_failed")}
        </p>
      )}
    </>
  );
}
