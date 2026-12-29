import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";

export type KitchenView = components["schemas"]["KitchenView"];
export type KitchenOrder = components["schemas"]["KitchenOrder"];
export type KitchenLine = components["schemas"]["KitchenLine"];
export type KitchenState = "in_kitchen" | "being_made" | "ready";

// A tap that gets no answer is given up, so that the buttons work again. Sending it again
// is safe: a mark or Seen that already happened changes nothing.
async function within<T>(ms: number, call: (signal: AbortSignal) => Promise<T>): Promise<T> {
  const giveUp = new AbortController();
  const timer = setTimeout(() => giveUp.abort(), ms);
  try {
    return await call(giveUp.signal);
  } finally {
    clearTimeout(timer);
  }
}

// The calls of the kitchen screen for one restaurant.
export function kitchenApi(client: ApiClient, rid: string, askMs = 10_000) {
  const order = (oid: string) => ({ params: { path: { rid, oid } } });
  return {
    // `dishes` go as the cook saw them: the server refuses the tap if one changed.
    mark: (oid: string, from: KitchenState, to: KitchenState, dishes: KitchenLine[]) =>
      within(askMs, async (signal) =>
        outcome(
          await client.POST("/api/restaurants/{rid}/kitchen/orders/{oid}/mark", {
            ...order(oid),
            body: {
              from,
              to,
              dishes: dishes.map(({ id, quantity, takeaway }) => ({ id, quantity, takeaway })),
            },
            signal,
          }),
        ),
      ),
    seen: (oid: string, ids: string[]) =>
      within(askMs, async (signal) =>
        outcome(
          await client.POST("/api/restaurants/{rid}/kitchen/orders/{oid}/seen", {
            ...order(oid),
            body: { dishes: ids },
            signal,
          }),
        ),
      ),
  };
}

export type KitchenApi = ReturnType<typeof kitchenApi>;
