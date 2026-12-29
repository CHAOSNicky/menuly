import { useCallback, useEffect, useState } from "react";

export type Load<T> = { status: "loading" } | { status: "error" } | { status: "ready"; value: T };

// Reads once, and again on `reload`. A read that is under way keeps what was there.
// `read` must be stable.
export function useLoad<T>(read: () => Promise<T | null>) {
  const [load, setLoad] = useState<Load<T>>({ status: "loading" });
  // Which read the value belongs to.
  const [round, setRound] = useState(0);
  const [done, setDone] = useState(0);
  const reload = useCallback(() => setRound((n) => n + 1), []);
  useEffect(() => {
    let live = true;
    const finish = (value: T | null) => {
      if (!live) return;
      setLoad(value === null ? { status: "error" } : { status: "ready", value });
      setDone(round);
    };
    read().then(finish, () => finish(null));
    return () => {
      live = false;
    };
  }, [read, round]);
  return { load, reload, done };
}
