import { QrCode } from "@menuly/publishing";
import { useT } from "@menuly/i18n";
import { useSession } from "@menuly/dashboard-shell";
import { useRestaurant } from "./RestaurantRoute";

// The restaurant's printed code, for every role. The route needs `qr.download`.
export function QrRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const { session } = useSession();
  const held =
    session.memberships.find((m) => m.restaurant_id === restaurant.id)?.capabilities ?? [];
  return (
    <>
      <h1>{t("qr.title")}</h1>
      <QrCode
        api="restaurant"
        rid={restaurant.id}
        live={restaurant.status !== "onboarding"}
        menuUrl={restaurant.public_url}
        {...(held.includes("tables.manage") ? { tablesPath: `/r/${restaurant.id}/tables` } : {})}
      />
    </>
  );
}
