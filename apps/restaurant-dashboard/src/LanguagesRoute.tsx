import { LanguagesScreen } from "@menuly/approvals";
import { useReadOnly } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { useRestaurant } from "./RestaurantRoute";

// The languages of the menu and their progress. The route needs `translation.languages.select`
// (route table).
export function LanguagesRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const readOnly = useReadOnly();
  return (
    <>
      <h1>{t("languages.title")}</h1>
      <LanguagesScreen
        key={restaurant.id}
        api="restaurant"
        rid={restaurant.id}
        mayPick={!readOnly}
      />
    </>
  );
}
