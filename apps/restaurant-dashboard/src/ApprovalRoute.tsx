import { MenuApproval } from "@menuly/approvals";
import { MenuState } from "@menuly/publishing";
import { useT } from "@menuly/i18n";
import { useRestaurant } from "./RestaurantRoute";

// The first approval of the whole menu; the email's link opens it. The route needs
// `content.approve` (route table).
export function ApprovalRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  return (
    <>
      <h1>{t("menu_approval.title")}</h1>
      <MenuApproval
        key={restaurant.id}
        rid={restaurant.id}
        itemPath={(iid) => `/r/${restaurant.id}/menu/items/${iid}`}
        // The approval publishes the menu: it goes live within seconds (D-42).
        published={<MenuState rid={restaurant.id} publicUrl={restaurant.public_url} />}
      />
    </>
  );
}
