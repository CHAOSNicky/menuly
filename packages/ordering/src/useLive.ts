import { useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "@menuly/auth-ui";
import type { LiveView } from "./ordersApi";

export type Connection = "ok" | "lost" | "signed_out";

// Replaces what changed, adds what is new and drops what is done.
function mergeById<T>(held: T[], changed: T[], id: (t: T) => string, done: (t: T) => boolean) {
  const all = new Map(held.map((t) => [id(t), t]));
  for (const t of changed) {
    if (done(t)) all.delete(id(t));
    else all.set(id(t), t);
  }
  return [...all.values()];
}

// The answer to "what changed since" put onto what the screen holds. A number lower than
// ours means the server sent everything again.
function merge(held: LiveView | null, next: LiveView): LiveView {
  if (!held || next.change_no < held.change_no) return next;
  return {
    change_no: next.change_no,
    now: next.now,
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

// The restaurant's live orders: asks again `pollMs` after each answer, for what changed since
// the last one, so a lost connection only delays and never loses anything.
export function useLive(rid: string, pollMs = 3000) {
  const { client } = useAuth();
  const [view, setView] = useState<LiveView | null>(null);
  const [connection, setConnection] = useState<Connection>("ok");
  const askNow = useRef<() => void>(() => undefined);

  useEffect(() => {
    let current = true;
    let held: LiveView | null = null;
    let timer: number | undefined;
    let asking = false;
    let again = false;

    const ask = async () => {
      window.clearTimeout(timer);
      if (asking) {
        again = true;
        return;
      }
      asking = true;
      let next: Connection = "lost";
      try {
        const { data, response } = await client.GET("/api/restaurants/{rid}/orders/live", {
          params: { path: { rid }, query: { since: held?.change_no ?? 0 } },
        });
        if (data) {
          next = "ok";
          held = merge(held, data);
          if (current) setView(held);
        } else if ([401, 403, 404].includes(response.status)) {
          next = "signed_out";
        }
      } catch {
        // No connection: ask again.
      }
      asking = false;
      if (!current) return;
      setConnection(next);
      if (next !== "signed_out") {
        timer = window.setTimeout(() => void ask(), again ? 0 : pollMs);
      }
      again = false;
    };

    askNow.current = () => void ask();
    void ask();
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [client, rid, pollMs]);

  const refresh = useCallback(() => askNow.current(), []);
  return { view, connection, refresh };
}
