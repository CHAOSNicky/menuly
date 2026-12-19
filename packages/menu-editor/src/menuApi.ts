import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";

export type Menu = components["schemas"]["Menu"];
export type MenuCategory = components["schemas"]["MenuCategory"];
export type MenuItem = components["schemas"]["MenuItem"];
export type PriceEntry = components["schemas"]["PriceEntry"];
export type PriceUpdateRequest = components["schemas"]["PriceUpdateRequest"];
export type PriceUpdateEntry = components["schemas"]["PriceUpdateEntry"];
export type PriceLabelCode = NonNullable<PriceEntry["label_code"]>;
export type ItemContent = components["schemas"]["ItemContent"];
export type ItemContentRequest = components["schemas"]["ItemContentRequest"];
export type AllergenCode = ItemContent["allergen_codes"][number];
export type DietaryClass = NonNullable<ItemContent["dietary_class"]>;
export type AllergenState = ItemContent["allergen_state"];
export type MenuApiKind = "restaurant" | "admin";

// The standard price labels and allergen groups, in the order the screens list them. The
// API contract holds the same sets (the Go test TestVocabListsMatch compares them).
export const PRICE_LABELS: PriceLabelCode[] = [
  "half",
  "full",
  "regular",
  "large",
  "plate",
  "single",
  "double",
];
export const ALLERGEN_CODES: AllergenCode[] = [
  "gluten_cereals",
  "crustaceans",
  "milk",
  "eggs",
  "fish",
  "peanuts",
  "tree_nuts",
  "soybeans",
  "sulphites",
];

// The calls of the menu screens for one restaurant, through the restaurant's own
// endpoints or the Menuly team's (the same bodies and answers).
export function menuApi(client: ApiClient, api: MenuApiKind, rid: string) {
  const admin = api === "admin";
  const path = { rid };
  return {
    getMenu: async () =>
      outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/menu", { params: { path } })
          : await client.GET("/api/restaurants/{rid}/menu", { params: { path } }),
      ),
    createCategory: async (name: string) => {
      const body = { name };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/categories", { params: { path }, body })
          : await client.POST("/api/restaurants/{rid}/categories", { params: { path }, body }),
      );
    },
    renameCategory: async (cid: string, name: string, version: number) => {
      const params = { path: { rid, cid } };
      const body = { name, version };
      return outcome(
        admin
          ? await client.PATCH("/api/admin/restaurants/{rid}/categories/{cid}", { params, body })
          : await client.PATCH("/api/restaurants/{rid}/categories/{cid}", { params, body }),
      );
    },
    reorderCategories: async (ids: string[]) => {
      const body = { ids };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/categories/order", {
              params: { path },
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/categories/order", { params: { path }, body }),
      );
    },
    setCategoryVisibility: async (
      cid: string,
      visibility: "visible" | "hidden",
      version: number,
    ) => {
      const params = { path: { rid, cid } };
      const body = { visibility, version };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/categories/{cid}/visibility", {
              params,
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/categories/{cid}/visibility", {
              params,
              body,
            }),
      );
    },
    archiveCategory: async (cid: string, version: number) => {
      const params = { path: { rid, cid } };
      const body = { version };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/categories/{cid}/archive", {
              params,
              body,
            })
          : await client.POST("/api/restaurants/{rid}/categories/{cid}/archive", { params, body }),
      );
    },
    createItem: async (body: components["schemas"]["ItemCreateRequest"]) =>
      outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/items", { params: { path }, body })
          : await client.POST("/api/restaurants/{rid}/items", { params: { path }, body }),
      ),
    saveDraft: async (iid: string, body: components["schemas"]["DraftSaveRequest"]) => {
      const params = { path: { rid, iid } };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/items/{iid}/revisions", {
              params,
              body,
            })
          : await client.POST("/api/restaurants/{rid}/items/{iid}/revisions", { params, body }),
      );
    },
    putPrices: async (iid: string, body: PriceUpdateRequest) => {
      const params = { path: { rid, iid } };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/items/{iid}/prices", { params, body })
          : await client.PUT("/api/restaurants/{rid}/items/{iid}/prices", { params, body }),
      );
    },
  };
}
