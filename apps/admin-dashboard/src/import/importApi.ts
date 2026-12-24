import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient, components } from "@menuly/api-client";

export type MenuImport = components["schemas"]["MenuImport"];
export type ImportRow = components["schemas"]["MenuImportRow"];
export type Applied = components["schemas"]["MenuImportApplied"];
export type ImportPage = components["schemas"]["MenuImportPage"];
export type ImportText = ImportRow["texts"][number];
export type RowEdit = components["schemas"]["MenuImportRowEdit"];
export type NewRow = components["schemas"]["MenuImportNewRow"];
export type TextEdit = components["schemas"]["MenuImportTextEdit"];
export type MenuLocale = TextEdit["locale"];
type UploadType = components["schemas"]["UploadRequest"]["content_type"];

export const MENU_LOCALES: MenuLocale[] = ["en", "kn", "hi", "ta"];

// The calls of one restaurant's menu upload (D-137).
export function importApi(client: ApiClient, rid: string) {
  const base = { params: { path: { rid } } };
  const one = (mid: string) => ({ params: { path: { rid, mid } } });
  return {
    requestUpload: async (file: File) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/uploads", {
          ...base,
          body: {
            purpose: "menu_source",
            filename: file.name,
            // The server refuses a type it does not take, and says why.
            content_type: (file.type || "application/octet-stream") as UploadType,
            byte_size: file.size,
          },
        }),
      ),
    completeUpload: async (aid: string) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/uploads/{aid}/complete", {
          params: { path: { rid, aid } },
        }),
      ),
    upload: async (aid: string) =>
      outcome(
        await client.GET("/api/admin/restaurants/{rid}/uploads/{aid}", {
          params: { path: { rid, aid } },
        }),
      ),
    estimate: async (assets: string[]) =>
      outcome(
        await client.GET("/api/admin/restaurants/{rid}/menu-imports/estimate", {
          params: { path: { rid }, query: { asset_ids: assets } },
          querySerializer: { array: { style: "form", explode: false } },
        }),
      ),
    start: async (assets: string[], locales: MenuLocale[]) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/menu-imports", {
          ...base,
          body: { asset_ids: assets, locales },
        }),
      ),
    list: async () => outcome(await client.GET("/api/admin/restaurants/{rid}/menu-imports", base)),
    read: async (mid: string) =>
      outcome(await client.GET("/api/admin/restaurants/{rid}/menu-imports/{mid}", one(mid))),
    retry: async (mid: string) =>
      outcome(await client.POST("/api/admin/restaurants/{rid}/menu-imports/{mid}/retry", one(mid))),
    discard: async (mid: string) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/menu-imports/{mid}/discard", one(mid)),
      ),
    addRow: async (mid: string, body: NewRow) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/menu-imports/{mid}/rows", {
          ...one(mid),
          body,
        }),
      ),
    editRow: async (mid: string, row: string, body: RowEdit) =>
      outcome(
        await client.PATCH("/api/admin/restaurants/{rid}/menu-imports/{mid}/rows/{row}", {
          params: { path: { rid, mid, row } },
          body,
        }),
      ),
    translationEstimate: async (mid: string) =>
      outcome(
        await client.GET(
          "/api/admin/restaurants/{rid}/menu-imports/{mid}/translation-estimate",
          one(mid),
        ),
      ),
    translate: async (mid: string) =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/menu-imports/{mid}/translate", one(mid)),
      ),
    apply: async (mid: string) =>
      outcome(await client.POST("/api/admin/restaurants/{rid}/menu-imports/{mid}/apply", one(mid))),
  };
}

// Sends a file to private storage with the signed form of its upload. No cookie goes along.
export async function sendFile(
  url: string,
  fields: Record<string, string>,
  file: File,
): Promise<boolean> {
  const form = new FormData();
  for (const [name, value] of Object.entries(fields)) form.append(name, value);
  form.append("file", file);
  const answer = await fetch(url, { method: "POST", body: form, credentials: "omit" });
  return answer.ok;
}
