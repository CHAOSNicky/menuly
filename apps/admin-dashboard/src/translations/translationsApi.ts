import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient, components } from "@menuly/api-client";
import type { TranslationLocale } from "@menuly/approvals";

type SheetBody = components["schemas"]["TranslationSheet"];
export type SheetRowData = SheetBody["rows"][number];
export type TranslationText = components["schemas"]["TranslationText"];
export type TranslationDraft = components["schemas"]["TranslationDraft"];
export type BatchEntry = { id: string; content_sha256: string };
export type BatchAction = "check" | "approve" | "discard" | "approve-own";

// The most translations one request can name.
export const BATCH_LIMIT = 300;

const BATCH_PATHS = {
  check: "/api/admin/restaurants/{rid}/translations/{locale}/check",
  approve: "/api/admin/restaurants/{rid}/translations/{locale}/approve",
  discard: "/api/admin/restaurants/{rid}/translations/{locale}/discard",
  "approve-own": "/api/admin/restaurants/{rid}/translations/{locale}/approve-own",
} as const;

// The calls of one restaurant's translation sheet in one language (T8a).
export function translationsApi(client: ApiClient, rid: string, locale: TranslationLocale) {
  const params = { path: { rid, locale } };
  return {
    sheet: async () =>
      outcome(await client.GET("/api/admin/restaurants/{rid}/translations/{locale}", { params })),
    save: async (body: TranslationDraft) =>
      outcome(
        await client.PUT("/api/admin/restaurants/{rid}/translations/{locale}", { params, body }),
      ),
    batch: async (action: BatchAction, translations: BatchEntry[]) =>
      outcome(await client.POST(BATCH_PATHS[action], { params, body: { translations } })),
    confirm: async (entry: BatchEntry & { source_sha256: string }) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/translations/{locale}/confirm", {
          params,
          body: { translations: [entry] },
        }),
      ),
    send: async (title: string, assignedTo: string | null, ids: string[]) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/translations/{locale}/review-requests", {
          params,
          body: { title, assigned_to: assignedTo, translation_ids: ids },
        }),
      ),
  };
}
