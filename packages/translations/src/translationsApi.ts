import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient, components } from "@menuly/api-client";
import type { TranslationLocale } from "@menuly/approvals";
import { namingRequest } from "@menuly/menu-editor";
import type { MenuApiKind } from "@menuly/menu-editor";

type SheetBody = components["schemas"]["TranslationSheet"];
export type SheetRowData = SheetBody["rows"][number];
export type TranslationText = components["schemas"]["TranslationText"];
export type TranslationDraft = components["schemas"]["TranslationDraft"];
export type BatchEntry = { id: string; content_sha256: string };
export type BatchAction = "check" | "discard";

// The most translations one request can name.
export const BATCH_LIMIT = 300;

const BATCH_PATHS = {
  check: "/api/admin/restaurants/{rid}/translations/{locale}/check",
  discard: "/api/admin/restaurants/{rid}/translations/{locale}/discard",
} as const;

// The calls of one restaurant's translation sheet in one language, through the restaurant's
// own endpoints (D-202) or the Menuly team's: the same paths, bodies and answers.
export function translationsApi(
  base: ApiClient,
  api: MenuApiKind,
  rid: string,
  locale: TranslationLocale,
  changeRequest: string | null = null,
) {
  const client = changeRequest === null ? base : namingRequest(base, changeRequest);
  const params = { path: { rid, locale } };
  const at = <P extends string>(path: P) =>
    (api === "admin" ? path : path.replace("/api/admin/", "/api/")) as P;
  return {
    sheet: async () =>
      outcome(
        await client.GET(at("/api/admin/restaurants/{rid}/translations/{locale}"), { params }),
      ),
    save: async (body: TranslationDraft) =>
      outcome(
        await client.PUT(at("/api/admin/restaurants/{rid}/translations/{locale}"), {
          params,
          body,
        }),
      ),
    batch: async (action: BatchAction, translations: BatchEntry[]) =>
      outcome(await client.POST(at(BATCH_PATHS[action]), { params, body: { translations } })),
    confirm: async (entry: BatchEntry & { source_sha256: string }) =>
      outcome(
        await client.POST(at("/api/admin/restaurants/{rid}/translations/{locale}/confirm"), {
          params,
          body: { translations: [entry] },
        }),
      ),
  };
}
