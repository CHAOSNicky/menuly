import type { ShellRoute } from "./routes";
import type { Session } from "./session";

// Whether a route is a restaurant route (its capability is the open restaurant's) or an
// internal one (the user's internal capabilities).
function isRestaurantRoute(route: ShellRoute): boolean {
  return (
    (route.scope ?? (route.path.includes(":rid") ? "restaurant" : "internal")) === "restaurant"
  );
}

// Whether the session holds the capability a route asks for. A route without one is open
// to every signed-in user. Hiding a link or a page is not a control; the server checks
// every request.
export function holds(session: Session, route: ShellRoute, rid: string | undefined): boolean {
  if (route.capability === undefined) return true;
  if (isRestaurantRoute(route)) {
    const open = session.memberships.find((m) => m.restaurant_id === rid);
    return open?.capabilities.includes(route.capability) ?? false;
  }
  return session.internal_capabilities.includes(route.capability);
}
