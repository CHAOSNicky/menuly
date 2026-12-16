import { useT } from "@menuly/i18n";
import { TwoStepLink } from "@menuly/dashboard-shell";
import { useRestaurant } from "./RestaurantRoute";

export function RestaurantHome() {
  const t = useT();
  const restaurant = useRestaurant();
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
      <TwoStepLink />
    </>
  );
}
