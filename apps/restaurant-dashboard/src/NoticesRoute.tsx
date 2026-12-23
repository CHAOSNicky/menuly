import { useT } from "@menuly/i18n";
import { Notices } from "./Notices";
import { useRestaurant } from "./RestaurantRoute";

// The changes by Menuly. The route needs `audit.restaurant.view` (route table).
export function NoticesRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  return (
    <>
      <h1>{t("notices.title")}</h1>
      <Notices key={restaurant.id} rid={restaurant.id} />
    </>
  );
}
