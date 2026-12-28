import { useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "@menuly/auth-ui";
import type { LiveView } from "./ordersApi";

// "no_access": logged in, but not allowed to see the orders just now.
export type Connection = "ok" | "lost" | "signed_out" | "no_access";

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
// ours means the server sent everything again, as does the answer to "since 0" (no `held`).
function merge(last: LiveView | null, next: LiveView): LiveView {
  const held =
    last && next.change_no >= last.change_no ? last : { tables: [], orders: [], calls: [] };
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
// the last one, so a lost connection only delays and never loses anything. A request with no
// answer in `askMs` is given up. Every `fullMs` it reads everything again, which also brings
// what no change number tells: a renamed table, a new right to cancel, an order that aged out.
export function useLive(rid: string, pollMs = 3000, askMs = 10_000, fullMs = 120_000) {
  const { client } = useAuth();
  const [view, setView] = useState<LiveView | null>(null);
  const [connection, setConnection] = useState<Connection>("ok");
  const askNow = useRef<() => void>(() => undefined);

  useEffect(() => {
    let current = true;
    let held: LiveView | null = null;
    let readAll = 0;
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
      const since = held && Date.now() - readAll < fullMs ? held.change_no : 0;
      const stop = new AbortController();
      const giveUp = window.setTimeout(() => stop.abort(), askMs);
      try {
        const { data, response } = await client.GET("/api/restaurants/{rid}/orders/live", {
          params: { path: { rid }, query: { since } },
          signal: stop.signal,
        });
        if (data) {
          next = "ok";
          if (since === 0) readAll = Date.now();
          held = merge(since === 0 ? null : held, data);
          if (current) setView(held);
        } else if (response.status === 401) {
          next = "signed_out";
        } else if (response.status === 403 || response.status === 404) {
          next = "no_access";
        }
      } catch {
        // No answer: ask again.
      }
      window.clearTimeout(giveUp);
      asking = false;
      if (!current) return;
      setConnection(next);
      if (next !== "signed_out") {
        const wait = next === "no_access" ? pollMs * 10 : pollMs;
        timer = window.setTimeout(() => void ask(), again ? 0 : wait);
      }
      again = false;
    };

    askNow.current = () => void ask();
    void ask();
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [client, rid, pollMs, askMs, fullMs]);

  const refresh = useCallback(() => askNow.current(), []);
  return { view, connection, refresh };
}
