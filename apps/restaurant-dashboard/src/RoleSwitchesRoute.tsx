import { RoleSwitches } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { useRestaurant } from "./RestaurantRoute";

// The Owner's role switches. The route needs `role_switches.manage` (route table).
export function RoleSwitchesRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  return (
    <>
      <h1>{t("role_switches.title")}</h1>
      <RoleSwitches key={restaurant.id} api="restaurant" rid={restaurant.id} />
    </>
  );
}
