import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Navigate, useParams } from "react-router";
import { useT } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import type { components } from "@menuly/api-client";

export type Restaurant = components["schemas"]["RestaurantForMember"];

type State =
  | { status: "loading" }
  | { status: "error" }
  | { status: "closed" }
  | { status: "ready"; restaurant: Restaurant };

const RestaurantContext = createContext<Restaurant | null>(null);

// The restaurant a route under /r/:rid shows. Only available inside RestaurantRoute.
export function useRestaurant(): Restaurant {
  const value = useContext(RestaurantContext);
  if (!value) throw new Error("RestaurantRoute is missing");
  return value;
}

// Opens the restaurant of the path before any of its screens. A 404 (no active
// membership, or no such restaurant) or a closed dashboard (403 `restaurant_access_closed`)
// reads the session again, so the stale membership is gone, and sends the user to the start
// page with a notice; never a blank screen or another restaurant's data (T6 review focus 5).
// A read-only restaurant (D-31) is told so at the top, in words for the screen: `finish` on
// the order screens, `none` where nothing is refused.
export function RestaurantRoute({
  children,
  readOnlyLine = "all",
}: {
  children: ReactNode;
  readOnlyLine?: "all" | "finish" | "none";
}) {
  const { rid } = useParams();
  // Keyed by the path's restaurant, so a switch never shows the previous one's data.
  return (
    <OpenRestaurant key={rid} rid={rid ?? ""} readOnlyLine={readOnlyLine}>
      {children}
    </OpenRestaurant>
  );
}

function OpenRestaurant({
  rid,
  children,
  readOnlyLine,
}: {
  rid: string;
  children: ReactNode;
  readOnlyLine: "all" | "finish" | "none";
}) {
  const t = useT();
  const { client, refresh } = useAuth();
  const [state, setState] = useState<State>({ status: "loading" });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let current = true;
    client.GET("/api/restaurants/{rid}", { params: { path: { rid } } }).then(
      async ({ data, response, error }) => {
        if (!current) return;
        if (data) {
          setState({ status: "ready", restaurant: data });
        } else if (
          response.status === 404 ||
          (response.status === 403 && error?.code === "restaurant_access_closed")
        ) {
          await refresh();
          if (current) setState({ status: "closed" });
        } else {
          setState({ status: "error" });
        }
      },
      () => {
        if (current) setState({ status: "error" });
      },
    );
    return () => {
      current = false;
    };
  }, [client, refresh, rid, tick]);

  if (state.status === "closed") return <Navigate to="/" replace state={{ closed: true }} />;
  if (state.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (state.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("restaurant.load_failed")}
        </p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setState({ status: "loading" });
            setTick((n) => n + 1);
          }}
        >
          {t("common.retry")}
        </button>
      </>
    );
  }
  const readOnly = state.restaurant.dashboard_access === "read_only";
  return (
    <RestaurantContext.Provider value={state.restaurant}>
      <ReadOnlyContext.Provider value={readOnly}>
        {readOnly && readOnlyLine !== "none" ? (
          <p role="status" className="shell-notice">
            {t(readOnlyLine === "finish" ? "restaurant.read_only_orders" : "restaurant.read_only")}
          </p>
        ) : null}
        {children}
      </ReadOnlyContext.Provider>
    </RestaurantContext.Provider>
  );
}
