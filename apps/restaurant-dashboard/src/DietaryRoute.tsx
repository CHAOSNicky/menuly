import { useT } from "@menuly/i18n";
import { DietaryConfirm } from "@menuly/menu-editor";
import { useRestaurant } from "./RestaurantRoute";

// Diet and allergen details that wait for a confirmation. The route needs
// `content.dietary_attributes.set` (route table).
export function DietaryRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  return (
    <>
      <h1>{t("dietary.title")}</h1>
      <DietaryConfirm key={restaurant.id} api="restaurant" rid={restaurant.id} />
    </>
  );
}
