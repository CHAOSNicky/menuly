import { PublishScreen } from "@menuly/publishing";
import { useRestaurant } from "./RestaurantRoute";

// The first publication (D-42). The route needs `content.approve` (route table).
export function PublishRoute() {
  const restaurant = useRestaurant();
  return (
    <PublishScreen
      key={restaurant.id}
      rid={restaurant.id}
      publicUrl={restaurant.public_url}
      approvePath={`/r/${restaurant.id}/menu/approve`}
    />
  );
}
