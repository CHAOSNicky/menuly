import { LiveOrders } from "@menuly/ordering";
import { useRestaurant } from "./RestaurantRoute";

// The live orders page. The route needs `orders.handle` (route table).
export function OrdersRoute() {
  const restaurant = useRestaurant();
  return <LiveOrders key={restaurant.id} rid={restaurant.id} />;
}
