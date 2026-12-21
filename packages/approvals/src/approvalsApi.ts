import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";

export type ReviewRequest = components["schemas"]["ReviewRequest"];
export type ReviewRequestSummary = components["schemas"]["ReviewRequestSummary"];
export type ReviewTarget = components["schemas"]["ReviewTarget"];
export type ReviewPriceEntry = components["schemas"]["ReviewPriceEntry"];
export type ReviewDecision = components["schemas"]["ReviewDecision"];
export type TranslationText = components["schemas"]["TranslationText"];
export type ItemContent = components["schemas"]["ItemContent"];
export type ReviewApiKind = "restaurant" | "admin";

// The calls of the review screens for one restaurant, through the restaurant's own endpoints
// or the Menuly team's (the same bodies and answers; the team's decisions carry evidence).
export function approvalsApi(client: ApiClient, api: ReviewApiKind, rid: string) {
  const admin = api === "admin";
  return {
    list: async () => {
      const params = { params: { path: { rid } } };
      return outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/review-requests", params)
          : await client.GET("/api/restaurants/{rid}/review-requests", params),
      );
    },
    get: async (id: string) => {
      const params = { params: { path: { rid, id } } };
      return outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/review-requests/{id}", params)
          : await client.GET("/api/restaurants/{rid}/review-requests/{id}", params),
      );
    },
    decide: async (
      id: string,
      decisions: ReviewDecision[],
      evidence?: components["schemas"]["Evidence"],
    ) => {
      const params = { params: { path: { rid, id } } };
      const body = { decisions, ...(evidence ? { evidence } : {}) };
      return outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/review-requests/{id}/decisions", {
              ...params,
              body,
            })
          : await client.POST("/api/restaurants/{rid}/review-requests/{id}/decisions", {
              ...params,
              body,
            }),
      );
    },
    // The team only: translations approved outside the app (D-110).
    externalApproval: async (
      id: string,
      body: components["schemas"]["ExternalTranslationsRequest"],
    ) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/review-requests/{id}/external-approvals", {
          params: { path: { rid, id } },
          body,
        }),
      ),
  };
}

export type TranslationLocale = components["schemas"]["Language"]["locale"];
export type LanguageApprover = components["schemas"]["Language"]["approver"];

// The language selection of one restaurant (D-51).
export function languagesApi(client: ApiClient, api: ReviewApiKind, rid: string) {
  const admin = api === "admin";
  return {
    list: async () => {
      const params = { params: { path: { rid } } };
      return outcome(
        admin
          ? await client.GET("/api/admin/restaurants/{rid}/languages", params)
          : await client.GET("/api/restaurants/{rid}/languages", params),
      );
    },
    setApprover: async (
      locale: TranslationLocale,
      approver: LanguageApprover,
      from: LanguageApprover,
    ) => {
      const params = { params: { path: { rid, locale } }, body: { approver, from } };
      return outcome(
        admin
          ? await client.PUT("/api/admin/restaurants/{rid}/languages/{locale}/approver", params)
          : await client.PUT("/api/restaurants/{rid}/languages/{locale}/approver", params),
      );
    },
  };
}
