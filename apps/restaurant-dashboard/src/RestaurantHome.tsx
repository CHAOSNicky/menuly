import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import { TwoStepLink, useSession } from "@menuly/dashboard-shell";
import { useRestaurant } from "./RestaurantRoute";

export function RestaurantHome() {
  const t = useT();
  const restaurant = useRestaurant();
  const { session } = useSession();
  const held =
    session.memberships.find((m) => m.restaurant_id === restaurant.id)?.capabilities ?? [];
  const base = `/r/${restaurant.id}`;
  return (
    <>
      <h1>{restaurant.display_name}</h1>
      {restaurant.dashboard_access === "read_only" ? (
        <p role="status" className="shell-notice">
          {t("restaurant.home.read_only")}
        </p>
      ) : null}
      <dl className="shell-details">
        <dt>{t("restaurant.home.address")}</dt>
        <dd>
          <a href={restaurant.public_url}>{restaurant.public_url}</a>
        </dd>
        <dt>{t("restaurant.home.status")}</dt>
        <dd>{t(`restaurant.status.${restaurant.status}`)}</dd>
      </dl>
      <nav aria-label={t("menu.title")}>
        <ul className="shell-links">
          <li>
            <Link to={`${base}/quick`}>{t("menu.link.quick")}</Link>
          </li>
          {held.includes("content.draft.edit") ? (
            <li>
              <Link to={`${base}/menu`}>{t("menu.link.edit")}</Link>
            </li>
          ) : null}
          {held.includes("catalog.tax_display.update") ? (
            <li>
              <Link to={`${base}/menu/settings`}>{t("menu.link.settings")}</Link>
            </li>
          ) : null}
        </ul>
      </nav>
      <TwoStepLink />
    </>
  );
}
