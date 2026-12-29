import { useCallback, useEffect, useState } from "react";
import type { Outcome } from "@menuly/dashboard-shell";

export type Read<T> = { status: "loading" } | { status: "error" } | { status: "ready"; data: T };

// Reads once and again on `reload`, which keeps what was there while it runs. A later read
// that fails keeps the last answer. `done` counts the reads that have ended. `read` must be
// stable.
export function useRead<T>(read: () => Promise<Outcome<T>>) {
  const [value, setValue] = useState<Read<T>>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [done, setDone] = useState(0);
  // Whether the latest read failed, also when an earlier answer is still shown.
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let live = true;
    const finish = (data: T | undefined) => {
      if (!live) return;
      setValue((was) =>
        data !== undefined
          ? { status: "ready", data }
          : was.status === "ready"
            ? was
            : { status: "error" },
      );
      setFailed(data === undefined);
      setDone((n) => n + 1);
    };
    read().then(
      (result) => finish(result.ok ? result.data : undefined),
      () => finish(undefined),
    );
    return () => {
      live = false;
    };
  }, [read, tick]);
  const reload = useCallback(() => setTick((n) => n + 1), []);
  const retry = useCallback(() => {
    setValue({ status: "loading" });
    setTick((n) => n + 1);
  }, []);
  return { value, done, failed, reload, retry };
}
