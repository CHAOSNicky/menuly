import { MembersPanel } from "@menuly/dashboard-shell";
import { useRestaurant } from "./RestaurantRoute";

export function MembersRoute() {
  const restaurant = useRestaurant();
  return (
    <>
      <h1>{restaurant.display_name}</h1>
      <MembersPanel rid={restaurant.id} api="restaurant" />
    </>
  );
}
