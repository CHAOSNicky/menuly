import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";

export type KitchenView = components["schemas"]["KitchenView"];
export type KitchenOrder = components["schemas"]["KitchenOrder"];
export type KitchenLine = components["schemas"]["KitchenLine"];
export type KitchenState = "in_kitchen" | "being_made" | "ready";

// The calls of the kitchen screen for one restaurant.
export function kitchenApi(client: ApiClient, rid: string) {
  const order = (oid: string) => ({ params: { path: { rid, oid } } });
  return {
    // `dishes` go as the cook saw them: the server refuses the tap if one changed.
    mark: async (oid: string, from: KitchenState, to: KitchenState, dishes: KitchenLine[]) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/kitchen/orders/{oid}/mark", {
          ...order(oid),
          body: {
            from,
            to,
            dishes: dishes.map(({ id, quantity, takeaway }) => ({ id, quantity, takeaway })),
          },
        }),
      ),
    seen: async (oid: string, ids: string[]) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/kitchen/orders/{oid}/seen", {
          ...order(oid),
          body: { dishes: ids },
        }),
      ),
  };
}

export type KitchenApi = ReturnType<typeof kitchenApi>;
