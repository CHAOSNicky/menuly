import { useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { LanguagesScreen, languagesApi } from "@menuly/approvals";
import type { TranslationLocale } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { outcome } from "@menuly/dashboard-shell";
import { LOCALES, Sheet } from "@menuly/translations";
import { namingRequest, useChangeRequest } from "@menuly/menu-editor";
import { useSession } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";

// The translation screens of the Menuly team for one restaurant (T8a).
export function RestaurantLanguagesRoute() {
  const t = useT();
  const { rid = "" } = useParams();
  const { session } = useSession();
  const { client } = useAuth();
  const scope = useSheetScope(rid);
  const request = useChangeRequest("admin", rid, scope?.onboarding);
  const mayPick = session.internal_capabilities.includes("restaurants.languages.select");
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
        mayPick={mayPick && scope !== null}
        change={{
          client: request.requestId === null ? client : namingRequest(client, request.requestId),
          locked: request.locked,
          bar: mayPick ? request.bar : null,
        }}
        sheetPath={
          session.internal_capabilities.includes("translation.review")
            ? (locale) => `/restaurants/${rid}/translations/${locale}`
            : undefined
        }
      />
    </>
  );
}

// Where the onboarding stands and which languages the menu shows. A failed read limits
// nothing: the server checks every request.
function useSheetScope(rid: string) {
  const { client } = useAuth();
  const [scope, setScope] = useState<{
    onboarding: "open" | "waiting" | "ended" | undefined;
    picked: TranslationLocale[] | undefined;
  } | null>(null);
  useEffect(() => {
    let live = true;
    const quiet = <T,>(read: Promise<T>) => read.catch(() => undefined);
    Promise.all([
      quiet(
        client
          .GET("/api/admin/restaurants/{rid}/menu", { params: { path: { rid } } })
          .then(outcome),
      ),
      quiet(languagesApi(client, "admin", rid).list()),
    ]).then(([menu, languages]) => {
      if (!live) return;
      setScope({
        onboarding: menu?.data?.onboarding,
        picked: languages?.data?.languages.filter((l) => l.enabled).map((l) => l.locale),
      });
    });
    return () => {
      live = false;
    };
  }, [client, rid]);
  return scope;
}

// The translation sheet, one language at a time. Until onboarding ends only the languages
// picked for the menu are translated (D-161).
export function TranslationSheetRoute() {
  const t = useT();
  const { rid = "", locale: asked } = useParams();
  const locale = LOCALES.find((l) => l === asked);
  const scope = useSheetScope(rid);
  const limited = scope !== null && scope.onboarding !== undefined && scope.onboarding !== "ended";
  const offered = (limited && scope.picked) || LOCALES;
  return (
    <>
      <p>
        <Link to={`/restaurants/${rid}/languages`}>{t("translation.back")}</Link>
      </p>
      <h1>{t("translation.title")}</h1>
      <nav aria-label={t("vocabulary.language")} className="shell-filters">
        {offered.map((l) => (
          <Link
            key={l}
            to={`/restaurants/${rid}/translations/${l}`}
            aria-current={l === locale ? "page" : undefined}
          >
            {t(`language.name.${l}`)}
          </Link>
        ))}
      </nav>
      {scope === null ? (
        <p role="status">{t("common.loading")}</p>
      ) : !locale ? (
        <p role="alert" className="auth-error">
          {t("translation.load_failed")}
        </p>
      ) : !offered.includes(locale) ? (
        <>
          <p>{t("send_menu.pick_languages")}</p>
          <Link to={`/restaurants/${rid}/languages`}>{t("send_menu.pick_link")}</Link>
        </>
      ) : (
        <Sheet
          key={`${rid}-${locale}`}
          api="admin"
          rid={rid}
          locale={locale}
          onboarding={scope.onboarding}
        />
      )}
    </>
  );
}
