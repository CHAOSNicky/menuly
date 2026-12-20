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
export type Evidence = components["schemas"]["Evidence"];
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
    // The restaurant's people, to name who agreed (the Menuly team only).
    listMembers: async () =>
      outcome(await client.GET("/api/admin/restaurants/{rid}/members", { params: { path } })),
    submitRevision: async (rev: string, version: number) => {
      const params = { path: { rid, rev } };
      const body = { version };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/submit", {
              params,
              body,
            })
          : await client.POST("/api/restaurants/{rid}/revisions/{rev}/submit", { params, body }),
      );
    },
    // The Menuly team: a draft goes to internal review.
    internalReview: async (rev: string, version: number) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/internal-review", {
          params: { path: { rid, rev } },
          body: { version },
        }),
      ),
    withdrawRevision: async (rev: string) => {
      const params = { path: { rid, rev } };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/withdraw", { params })
          : await client.POST("/api/restaurants/{rid}/revisions/{rev}/withdraw", { params }),
      );
    },
    // The Owner or a Manager, in the app.
    approveRevision: async (rev: string, contentSha256: string) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/revisions/{rev}/approve", {
          params: { path: { rid, rev } },
          body: { content_sha256: contentSha256 },
        }),
      ),
    requestChanges: async (rev: string, contentSha256: string, comment: string) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/revisions/{rev}/request-changes", {
          params: { path: { rid, rev } },
          body: { content_sha256: contentSha256, comment },
        }),
      ),
    // The Menuly team.
    approveOnBehalf: async (rev: string, contentSha256: string, evidence: Evidence) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/approve-on-behalf", {
          params: { path: { rid, rev } },
          body: { content_sha256: contentSha256, evidence },
        }),
      ),
    requestChangesOnBehalf: async (
      rev: string,
      contentSha256: string,
      comment: string,
      evidence: Evidence,
    ) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/request-changes", {
          params: { path: { rid, rev } },
          body: { content_sha256: contentSha256, comment, evidence },
        }),
      ),
    externalApproval: async (
      rev: string,
      contentSha256: string,
      approverUserId: string,
      evidence: Evidence,
    ) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/external-approvals", {
          params: { path: { rid, rev } },
          body: { content_sha256: contentSha256, approver_user_id: approverUserId, evidence },
        }),
      ),
    sendRevision: async (rev: string) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/send", {
          params: { path: { rid, rev } },
        }),
      ),
    returnRevision: async (rev: string, comment: string | null) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/revisions/{rev}/return", {
          params: { path: { rid, rev } },
          body: { comment },
        }),
      ),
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
