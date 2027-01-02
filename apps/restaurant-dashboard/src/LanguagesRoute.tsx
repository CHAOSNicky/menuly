import { LanguagesScreen } from "@menuly/approvals";
import { useReadOnly, useSession } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { useRestaurant } from "./RestaurantRoute";

// The languages of the menu and their progress. The route needs `translation.languages.select`
// (route table).
export function LanguagesRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const readOnly = useReadOnly();
  const { session } = useSession();
  const mayTranslate = session.memberships
    .find((m) => m.restaurant_id === restaurant.id)
    ?.capabilities.includes("translation.approve");
  return (
    <>
      <h1>{t("languages.title")}</h1>
      <LanguagesScreen
        key={restaurant.id}
        api="restaurant"
        rid={restaurant.id}
        mayPick={!readOnly}
        sheetPath={
          mayTranslate ? (locale) => `/r/${restaurant.id}/translations/${locale}` : undefined
        }
      />
    </>
  );
}
