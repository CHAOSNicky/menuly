import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";
import { namingRequest } from "@menuly/menu-editor";

export type Standing = components["schemas"]["PublicationStanding"];
export type Version = components["schemas"]["PublicationVersion"];
export type Subscription = components["schemas"]["Subscription"];

// Going back writes a whole menu again, which takes a while on a large one.
const RESTORE_WAIT_MS = 180_000;

// The restaurant's own calls about its live menu and its trial.
export function publishingApi(client: ApiClient, rid: string) {
  const params = { params: { path: { rid } } };
  return {
    standing: async () =>
      outcome(await client.GET("/api/restaurants/{rid}/publications/current", params)),
    preview: async () =>
      outcome(await client.GET("/api/restaurants/{rid}/publications/preview", params)),
    publish: async (menu_sha256: string) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/publications", {
          ...params,
          body: { menu_sha256 },
        }),
      ),
    subscription: async () =>
      outcome(await client.GET("/api/restaurants/{rid}/subscription", params)),
  };
}

// The Menuly team's calls for one restaurant.
export function teamApi(client: ApiClient, rid: string) {
  const params = { params: { path: { rid } } };
  return {
    versions: async (before?: number) =>
      outcome(
        await client.GET("/api/admin/restaurants/{rid}/publications", {
          params: { path: { rid }, query: before === undefined ? {} : { before } },
        }),
      ),
    version: async (no: number) =>
      outcome(
        await client.GET("/api/admin/restaurants/{rid}/publications/{no}/preview", {
          params: { path: { rid, no: String(no) } },
        }),
      ),
    // Names the restaurant's recorded request (D-144).
    restore: async (no: number, current: number, changeRequest: string) =>
      outcome(
        await namingRequest(client, changeRequest).POST(
          "/api/admin/restaurants/{rid}/publications/{no}/restore",
          {
            params: { path: { rid, no: String(no) } },
            body: { current },
            signal: AbortSignal.timeout(RESTORE_WAIT_MS),
          },
        ),
      ),
    subscription: async () =>
      outcome(await client.GET("/api/admin/restaurants/{rid}/subscription", params)),
    recordPaidUntil: async (paid_until: string, from: string | null) =>
      outcome(
        await client.PUT("/api/admin/restaurants/{rid}/subscription", {
          ...params,
          body: { paid_until, from },
        }),
      ),
    moveTrialEnd: async (ends_at: string) =>
      outcome(
        await client.PUT("/api/admin/restaurants/{rid}/subscription/trial-end", {
          ...params,
          body: { ends_at },
        }),
      ),
    churn: async (reason: string) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/churn", { ...params, body: { reason } }),
      ),
    pause: async (reason: string) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/menu-pause", {
          ...params,
          body: { reason },
        }),
      ),
    resume: async () =>
      outcome(await client.POST("/api/admin/restaurants/{rid}/menu-resume", params)),
  };
}
