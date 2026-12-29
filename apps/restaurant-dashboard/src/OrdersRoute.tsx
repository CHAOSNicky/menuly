import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useReadOnly } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { Kitchen, LiveOrders, OrderingSettings, Tables, TakeOrder } from "@menuly/ordering";
import { useRestaurant } from "./RestaurantRoute";

// The live orders page. The route needs `orders.handle` (route table).
export function OrdersRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const readOnly = useReadOnly();
  return (
    <LiveOrders
      key={restaurant.id}
      rid={restaurant.id}
      takeOrder={
        readOnly ? undefined : (
          <Link to={`/r/${restaurant.id}/orders/new`}>{t("ordering.take.title")}</Link>
        )
      }
    />
  );
}

// Named in the kitchen's language, as it stands inside the kitchen screen.
function BackToOrders({ to }: { to: string }) {
  const t = useT();
  return <Link to={to}>{t("kitchen.back")}</Link>;
}

// The kitchen screen. The route needs `orders.handle` and has no frame.
export function KitchenRoute() {
  const restaurant = useRestaurant();
  return (
    <Kitchen
      key={restaurant.id}
      rid={restaurant.id}
      back={<BackToOrders to={`/r/${restaurant.id}/orders`} />}
    />
  );
}

// An order taken by hand. The route needs `orders.handle`.
export function TakeOrderRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const readOnly = useReadOnly();
  // A new order is refused; the line at the top says what can still be done.
  if (readOnly) {
    return (
      <p>
        <Link to={`/r/${restaurant.id}/orders`}>{t("ordering.take.back")}</Link>
      </p>
    );
  }
  return (
    <TakeOrder
      key={restaurant.id}
      rid={restaurant.id}
      back={
        <p>
          <Link to={`/r/${restaurant.id}/orders`}>{t("ordering.take.back")}</Link>
        </p>
      }
    />
  );
}

// Tables, their QR codes and the ordering settings. The route needs `tables.manage`; the
// cancel setting is the Owner's.
export function TablesRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  const { state } = useAuth();
  const readOnly = useReadOnly();
  const canSetCancelRule =
    state.status === "signed_in" &&
    state.session.memberships.some(
      (m) =>
        m.restaurant_id === restaurant.id && m.capabilities.includes("orders.cancel_rule.manage"),
    );
  return (
    <>
      <h1>{restaurant.display_name}</h1>
      <Tables key={`t${restaurant.id}`} rid={restaurant.id} api="restaurant" locked={readOnly} />
      <OrderingSettings
        key={`s${restaurant.id}`}
        rid={restaurant.id}
        api="restaurant"
        locked={readOnly}
        canSetCancelRule={canSetCancelRule}
        taxLink={<Link to={`/r/${restaurant.id}/menu/settings`}>{t("menu.link.settings")}</Link>}
      />
    </>
  );
}
