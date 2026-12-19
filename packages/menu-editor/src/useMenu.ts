import { useCallback, useEffect, useState } from "react";
import { useAuth } from "@menuly/auth-ui";
import { menuApi } from "./menuApi";
import type { Menu, MenuApiKind } from "./menuApi";

export type MenuLoad =
  { status: "loading" } | { status: "error" } | { status: "ready"; menu: Menu; generation: number };

// The restaurant's menu read, loaded once and again on `reload` (after a change or a 409).
// The screen keeps showing the last menu while a reload runs.
export function useMenu(api: MenuApiKind, rid: string) {
  const { client } = useAuth();
  const [load, setLoad] = useState<MenuLoad>({ status: "loading" });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let current = true;
    menuApi(client, api, rid)
      .getMenu()
      .then(
        (result) => {
          if (!current) return;
          if (result.ok && result.data) {
            const menu = result.data;
            setLoad((was) => ({
              status: "ready",
              menu,
              generation: was.status === "ready" ? was.generation + 1 : 1,
            }));
          } else setLoad({ status: "error" });
        },
        () => {
          if (current) setLoad({ status: "error" });
        },
      );
    return () => {
      current = false;
    };
  }, [client, api, rid, tick]);

  const reload = useCallback(() => setTick((n) => n + 1), []);
  const retry = useCallback(() => {
    setLoad({ status: "loading" });
    setTick((n) => n + 1);
  }, []);
  return { load, reload, retry };
}
