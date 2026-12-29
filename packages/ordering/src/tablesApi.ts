import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";

export type Table = components["schemas"]["Table"];
export type Settings = components["schemas"]["OrderingSettings"];
export type TablesApiKind = "restaurant" | "admin";

// The calls of the table and ordering setup, through the restaurant's own endpoints or the
// Menuly team's (the same bodies and answers).
export function tablesApi(client: ApiClient, api: TablesApiKind, rid: string) {
  const admin = api === "admin";
  const at = { params: { path: { rid } } };
  const one = (tid: string) => ({ params: { path: { rid, tid } } });
  return {
    qrUrl: (tid: string, format: "png" | "svg") =>
      `/api/${admin ? "admin/" : ""}restaurants/${rid}/tables/${tid}/qr?format=${format}`,
    list: async () =>
      outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/tables", at)
          : await client.GET("/api/restaurants/{rid}/tables", at),
      ),
    add: async (labels: string[]) =>
      outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/tables", { ...at, body: { labels } })
          : await client.POST("/api/restaurants/{rid}/tables", { ...at, body: { labels } }),
      ),
    rename: async (tid: string, label: string) =>
      outcome(
        admin
          ? await client.PATCH("/api/admin/restaurants/{rid}/tables/{tid}", {
              ...one(tid),
              body: { label },
            })
          : await client.PATCH("/api/restaurants/{rid}/tables/{tid}", {
              ...one(tid),
              body: { label },
            }),
      ),
    remove: async (tid: string) =>
      outcome(
        admin
          ? await client.DELETE("/api/admin/restaurants/{rid}/tables/{tid}", one(tid))
          : await client.DELETE("/api/restaurants/{rid}/tables/{tid}", one(tid)),
      ),
    settings: async () =>
      outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/ordering-settings", at)
          : await client.GET("/api/restaurants/{rid}/ordering-settings", at),
      ),
    setOrdering: async (
      next: Pick<Settings, "ordering_on" | "order_route">,
      from: Pick<Settings, "ordering_on" | "order_route">,
    ) => {
      const body = { ...next, from };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/ordering-settings", { ...at, body })
          : await client.PUT("/api/restaurants/{rid}/ordering-settings", { ...at, body }),
      );
    },
    setCancelRule: async (rule: Settings["cancel_rule"], from: Settings["cancel_rule"]) => {
      const body = { cancel_rule: rule, from };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/ordering-settings/cancel-rule", {
              ...at,
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/ordering-settings/cancel-rule", {
              ...at,
              body,
            }),
      );
    },
    setKitchenLocale: async (
      next: Settings["kitchen_locale"],
      from: Settings["kitchen_locale"],
    ) => {
      const body = { kitchen_locale: next, from };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/ordering-settings/kitchen-locale", {
              ...at,
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/ordering-settings/kitchen-locale", {
              ...at,
              body,
            }),
      );
    },
  };
}
