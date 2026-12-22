import { LanguagesScreen } from "@menuly/approvals";
import { useSession } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { useRestaurant } from "./RestaurantRoute";

// Who approves each language of the menu (D-51). The route needs `translation.languages.select`
// (route table); a read-only restaurant shows the choices without saving them.
export function LanguagesRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const { session } = useSession();
  const held =
    session.memberships.find((m) => m.restaurant_id === restaurant.id)?.capabilities ?? [];
  return (
    <>
      <h1>{t("languages.title")}</h1>
      <LanguagesScreen
        key={restaurant.id}
        api="restaurant"
        rid={restaurant.id}
        canSelect={
          held.includes("translation.languages.select") && restaurant.dashboard_access === "full"
        }
      />
    </>
  );
}
