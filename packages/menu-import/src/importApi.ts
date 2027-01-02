import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient, components } from "@menuly/api-client";
import type { MenuApiKind } from "@menuly/menu-editor";

export type MenuImport = components["schemas"]["MenuImport"];
export type ImportRow = components["schemas"]["MenuImportRow"];
export type Applied = components["schemas"]["MenuImportApplied"];
export type Preview = components["schemas"]["MenuImportPreview"];
export type ImportPage = components["schemas"]["MenuImportPage"];
export type ImportText = ImportRow["texts"][number];
export type RowEdit = components["schemas"]["MenuImportRowEdit"];
export type NewRow = components["schemas"]["MenuImportNewRow"];
export type TextEdit = components["schemas"]["MenuImportTextEdit"];
export type MenuLocale = TextEdit["locale"];

export const MENU_LOCALES: MenuLocale[] = ["en", "kn", "hi", "ta"];

// The calls of one restaurant's menu upload (D-137), through the restaurant's own
// endpoints (D-202) or the Menuly team's: the same paths, bodies and answers.
export function importApi(client: ApiClient, api: MenuApiKind, rid: string) {
  const at = <P extends string>(path: P) =>
    (api === "admin" ? path : path.replace("/api/admin/", "/api/")) as P;
  const base = { params: { path: { rid } } };
  const one = (mid: string) => ({ params: { path: { rid, mid } } });
  return {
    estimate: async (assets: string[]) =>
      outcome(
        await client.GET(at("/api/admin/restaurants/{rid}/menu-imports/estimate"), {
          params: { path: { rid }, query: { asset_ids: assets } },
          querySerializer: { array: { style: "form", explode: false } },
        }),
      ),
    start: async (assets: string[], locales: MenuLocale[]) =>
      outcome(
        await client.POST(at("/api/admin/restaurants/{rid}/menu-imports"), {
          ...base,
          body: { asset_ids: assets, locales },
        }),
      ),
    list: async () =>
      outcome(await client.GET(at("/api/admin/restaurants/{rid}/menu-imports"), base)),
    read: async (mid: string) =>
      outcome(await client.GET(at("/api/admin/restaurants/{rid}/menu-imports/{mid}"), one(mid))),
    retry: async (mid: string) =>
      outcome(
        await client.POST(at("/api/admin/restaurants/{rid}/menu-imports/{mid}/retry"), one(mid)),
      ),
    discard: async (mid: string) =>
      outcome(
        await client.POST(at("/api/admin/restaurants/{rid}/menu-imports/{mid}/discard"), one(mid)),
      ),
    addRow: async (mid: string, body: NewRow) =>
      outcome(
        await client.POST(at("/api/admin/restaurants/{rid}/menu-imports/{mid}/rows"), {
          ...one(mid),
          body,
        }),
      ),
    editRow: async (mid: string, row: string, body: RowEdit) =>
      outcome(
        await client.PATCH(at("/api/admin/restaurants/{rid}/menu-imports/{mid}/rows/{row}"), {
          params: { path: { rid, mid, row } },
          body,
        }),
      ),
    translationEstimate: async (mid: string) =>
      outcome(
        await client.GET(
          at("/api/admin/restaurants/{rid}/menu-imports/{mid}/translation-estimate"),
          one(mid),
        ),
      ),
    translate: async (mid: string) =>
      outcome(
        await client.POST(
          at("/api/admin/restaurants/{rid}/menu-imports/{mid}/translate"),
          one(mid),
        ),
      ),
    apply: async (mid: string) =>
      outcome(
        await client.POST(at("/api/admin/restaurants/{rid}/menu-imports/{mid}/apply"), one(mid)),
      ),
    // The restaurant looks at the menu as it will be, then adds exactly that (D-202).
    preview: async (mid: string) =>
      outcome(await client.GET("/api/restaurants/{rid}/menu-imports/{mid}/preview", one(mid))),
    publish: async (mid: string, seen: string, dietaryConfirmed: boolean) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/menu-imports/{mid}/apply", {
          ...one(mid),
          body: { seen_sha256: seen, dietary_confirmed: dietaryConfirmed },
        }),
      ),
  };
}
