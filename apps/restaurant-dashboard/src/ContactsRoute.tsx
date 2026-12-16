import { useT } from "@menuly/i18n";
import { ContactsForm, useSession } from "@menuly/dashboard-shell";
import { useRestaurant } from "./RestaurantRoute";

export function ContactsRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const { session } = useSession();
  const membership = session.memberships.find((m) => m.restaurant_id === restaurant.id);
  // A read-only restaurant refuses every change, so the form is not offered (T5 R2).
  const canEdit =
    restaurant.dashboard_access === "full" &&
    (membership?.capabilities.includes("profile.contacts.edit") ?? false);
  return (
    <>
      <h1>{t("contacts.title")}</h1>
      <ContactsForm rid={restaurant.id} api="restaurant" canEdit={canEdit} />
    </>
  );
}
