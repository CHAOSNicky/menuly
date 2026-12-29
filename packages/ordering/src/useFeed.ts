import { useCallback, useEffect, useRef, useState } from "react";

// "no_access": logged in, but not allowed to see the orders just now.
type Connection = "ok" | "lost" | "signed_out" | "no_access";

type Answer<V> = Promise<{ data?: V; response: Response }>;

// Asks again `pollMs` after each answer, for what changed since the last one, so a lost
// connection only delays and never loses anything. A request with no answer in `askMs` is
// given up. Every `fullMs` it reads everything again, which also brings what no change number
// tells: a renamed table, a new right to cancel, an order that aged out.
//
// `ask` comes from useCallback and `merge` from a module: a new one on each render would
// restart the loop. `merge` gets no `held` when everything was asked for.
export function useFeed<V extends { change_no: number }>(
  ask: (since: number, signal: AbortSignal) => Answer<V>,
  merge: (held: V | null, next: V) => V,
  { pollMs = 3000, askMs = 10_000, fullMs = 120_000 } = {},
) {
  const [view, setView] = useState<V | null>(null);
  const [connection, setConnection] = useState<Connection>("ok");
  const askNow = useRef<() => void>(() => undefined);

  useEffect(() => {
    let current = true;
    let held: V | null = null;
    let readAll = 0;
    let timer: number | undefined;
    let asking = false;
    let again = false;

    const run = async () => {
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
        const { data, response } = await ask(since, stop.signal);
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
        timer = window.setTimeout(() => void run(), again ? 0 : wait);
      }
      again = false;
    };

    askNow.current = () => void run();
    void run();
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [ask, merge, pollMs, askMs, fullMs]);

  const refresh = useCallback(() => askNow.current(), []);
  return { view, connection, refresh };
}

// Replaces what changed, adds what is new and drops what is done.
export function mergeById<T>(
  held: T[],
  changed: T[],
  id: (t: T) => string,
  done: (t: T) => boolean,
) {
  const all = new Map(held.map((t) => [id(t), t]));
  for (const t of changed) {
    if (done(t)) all.delete(id(t));
    else all.set(id(t), t);
  }
  return [...all.values()];
}
