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
export type Offer = components["schemas"]["Offer"];
export type Draft = components["schemas"]["Draft"];
export type MenuApiKind = "restaurant" | "admin";
export type MenuSettingsValue = components["schemas"]["MenuSettings"];
export type TaxDisplay = MenuSettingsValue["tax_display"];
export type UnavailableRule = MenuSettingsValue["unavailable_default"];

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

// The client whose changes name the restaurant's recorded request (D-144); only the
// Menuly team's screens pass one.
export function namingRequest(client: ApiClient, id: string): ApiClient {
  type Send = (path: string, init?: { headers?: object }) => unknown;
  const add =
    (send: unknown): Send =>
    (path, init) =>
      (send as Send)(path, {
        ...init,
        headers: { ...init?.headers, "X-Menuly-Change-Request": id },
      });
  return {
    ...client,
    POST: add(client.POST),
    PUT: add(client.PUT),
    PATCH: add(client.PATCH),
    DELETE: add(client.DELETE),
  } as unknown as ApiClient;
}

// The calls of the menu screens for one restaurant, through the restaurant's own
// endpoints or the Menuly team's (the same bodies and answers).
export function menuApi(
  base: ApiClient,
  api: MenuApiKind,
  rid: string,
  changeRequest: string | null = null,
) {
  const client = changeRequest === null ? base : namingRequest(base, changeRequest);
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
    reorderItems: async (cid: string, ids: string[]) => {
      const params = { path: { rid, cid } };
      const body = { ids };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/categories/{cid}/items/order", {
              params,
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/categories/{cid}/items/order", {
              params,
              body,
            }),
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
    save: async (iid: string, body: components["schemas"]["DraftSaveRequest"]) => {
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
    setAvailability: async (
      iid: string,
      availability: "available" | "unavailable",
      version: number,
    ) => {
      const params = { path: { rid, iid } };
      const body = { availability, version };
      return outcome(
        admin
          ? await client.PATCH("/api/admin/restaurants/{rid}/items/{iid}/availability", {
              params,
              body,
            })
          : await client.PATCH("/api/restaurants/{rid}/items/{iid}/availability", { params, body }),
      );
    },
    // `null` follows the restaurant's default.
    setUnavailableDisplay: async (
      iid: string,
      unavailableDisplay: "hide" | "show_as_unavailable" | null,
      version: number,
    ) => {
      const params = { path: { rid, iid } };
      const body = { unavailable_display: unavailableDisplay, version };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/items/{iid}/unavailable-display", {
              params,
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/items/{iid}/unavailable-display", {
              params,
              body,
            }),
      );
    },
    setItemVisibility: async (iid: string, visibility: "visible" | "hidden", version: number) => {
      const params = { path: { rid, iid } };
      const body = { visibility, version };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/items/{iid}/visibility", {
              params,
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/items/{iid}/visibility", { params, body }),
      );
    },
    setTaxDisplay: async (taxDisplay: TaxDisplay, version: number) => {
      const body = { tax_display: taxDisplay, version };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/menu-settings/tax-display", {
              params: { path },
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/menu-settings/tax-display", {
              params: { path },
              body,
            }),
      );
    },
    setSearchIndexing: async (searchIndexable: boolean, version: number) => {
      const body = { search_indexable: searchIndexable, version };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/menu-settings/search-indexing", {
              params: { path },
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/menu-settings/search-indexing", {
              params: { path },
              body,
            }),
      );
    },
    setUnavailableDefault: async (value: UnavailableRule, version: number) => {
      const body = { unavailable_default: value, version };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/menu-settings/unavailable-default", {
              params: { path },
              body,
            })
          : await client.PUT("/api/restaurants/{rid}/menu-settings/unavailable-default", {
              params: { path },
              body,
            }),
      );
    },
    savePhotos: async (body: components["schemas"]["PhotoSaveRequest"]) =>
      outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/photos", { params: { path }, body })
          : await client.POST("/api/restaurants/{rid}/photos", { params: { path }, body }),
      ),
    withdrawRevision: async (rev: string) => {
      const params = { path: { rid, rev } };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/withdraw", { params })
          : await client.POST("/api/restaurants/{rid}/revisions/{rev}/withdraw", { params }),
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
