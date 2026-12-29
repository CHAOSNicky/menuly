import { useCallback } from "react";
import { useAuth } from "@menuly/auth-ui";
import type { LiveView } from "./ordersApi";
import { mergeById, useFeed } from "./useFeed";

// The answer to "what changed since" put onto what the screen holds. A number lower than
// ours means the server sent everything again, as does the answer to "since 0" (no `held`).
function merge(last: LiveView | null, next: LiveView): LiveView {
  const held =
    last && next.change_no >= last.change_no ? last : { tables: [], orders: [], calls: [] };
  return {
    change_no: next.change_no,
    now: next.now,
    // Told with every answer while it holds, so the newest one counts.
    ...(next.kitchen_silent_since ? { kitchen_silent_since: next.kitchen_silent_since } : {}),
    tables: mergeById(
      held.tables,
      next.tables,
      (t) => t.table_id,
      (t) => !t.visit && t.phones.length === 0,
    ).sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true })),
    orders: mergeById(
      held.orders,
      next.orders,
      (o) => o.id,
      (o) => o.closed,
    ).sort((a, b) => a.placed_at.localeCompare(b.placed_at)),
    calls: mergeById(
      held.calls,
      next.calls,
      (c) => c.id,
      (c) => c.answered,
    ).sort((a, b) => a.called_at.localeCompare(b.called_at)),
  };
}

// The restaurant's live orders.
export function useLive(rid: string, pollMs?: number, askMs?: number, fullMs?: number) {
  const { client } = useAuth();
  const ask = useCallback(
    (since: number, signal: AbortSignal) =>
      client.GET("/api/restaurants/{rid}/orders/live", {
        params: { path: { rid }, query: { since } },
        signal,
      }),
    [client, rid],
  );
  return useFeed<LiveView>(ask, merge, {
    ...(pollMs ? { pollMs } : {}),
    ...(askMs ? { askMs } : {}),
    ...(fullMs ? { fullMs } : {}),
  });
}
