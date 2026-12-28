import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";
import { namingRequest } from "@menuly/menu-editor";
import type { MenuApiKind } from "@menuly/menu-editor";

export type Branding = components["schemas"]["Branding"];
export type BrandingSave = components["schemas"]["BrandingSaveRequest"];

// The path that the restaurant's pictures and preview photos are read under.
export const brandingBase = (api: MenuApiKind, rid: string) =>
  `/api/${api === "admin" ? "admin/" : ""}restaurants/${rid}/branding`;

// The calls of the Branding and preview pages, through the restaurant's own endpoints or the
// Menuly team's (the same bodies and answers).
export function brandingApi(
  base: ApiClient,
  api: MenuApiKind,
  rid: string,
  changeRequest: string | null = null,
) {
  const client = changeRequest === null ? base : namingRequest(base, changeRequest);
  const admin = api === "admin";
  const params = { params: { path: { rid } } };
  return {
    read: async () =>
      outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/branding", params)
          : await client.GET("/api/restaurants/{rid}/branding", params),
      ),
    preview: async () =>
      outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/branding/preview", params)
          : await client.GET("/api/restaurants/{rid}/branding/preview", params),
      ),
    save: async (body: BrandingSave) =>
      outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/branding", { ...params, body })
          : await client.PUT("/api/restaurants/{rid}/branding", { ...params, body }),
      ),
  };
}
