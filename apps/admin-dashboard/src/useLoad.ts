import { useCallback, useEffect, useState } from "react";
import type { Outcome } from "@menuly/dashboard-shell";

export type LoadState<T> =
  { status: "loading" } | { status: "error" } | { status: "ready"; data: T };

// Loads one thing for a screen. `fetcher` must be stable (useCallback) over what it reads:
// a new one loads again. `reload` refreshes without a loading state; `retry` shows it.
export function useLoad<T>(fetcher: () => Promise<Outcome<T>>) {
  const [state, setState] = useState<LoadState<T>>({ status: "loading" });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let current = true;
    fetcher().then(
      (result) => {
        if (!current) return;
        setState(
          result.ok && result.data !== undefined
            ? { status: "ready", data: result.data }
            : { status: "error" },
        );
      },
      () => {
        if (current) setState({ status: "error" });
      },
    );
    return () => {
      current = false;
    };
  }, [fetcher, tick]);

  const reload = useCallback(() => setTick((n) => n + 1), []);
  const retry = useCallback(() => {
    setState({ status: "loading" });
    setTick((n) => n + 1);
  }, []);
  return { state, reload, retry };
}
