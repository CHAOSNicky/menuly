import { Link, useParams } from "react-router";
import { LanguagesScreen } from "@menuly/approvals";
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
      />
    </>
  );
}
