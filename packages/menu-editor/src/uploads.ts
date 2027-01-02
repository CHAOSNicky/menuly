import type { ApiClient, components } from "@menuly/api-client";
import type { MessageKey } from "@menuly/i18n";
import { outcome } from "@menuly/dashboard-shell";
import type { MenuApiKind } from "./menuApi";

// What a file is uploaded as: a page of a printed menu, a dish photo,
// the screenshot of a restaurant's request (the team's only), or the restaurant's logo or
// cover. Each has its own paths, because each needs another capability.
export type UploadTarget = "menu" | "photo" | "proof" | "logo" | "cover";

export type UploadResult =
  | { ok: true; asset: string; pages: number | null }
  // `code` is a refusal of the server, `upload_failed`, or `stopped`.
  | { ok: false; code: string };

export interface UploadHooks {
  // The file is in storage and the server checks it.
  checking(): void;
  // Nobody waits for this file any more.
  stopped(): boolean;
  // The check takes longer than usual.
  slow?(): void;
  // Ends the upload at once and cuts off the file that is being sent.
  signal?: AbortSignal;
}

// The pictures a dish photo and a screenshot can be.
export const PICTURE_TYPES = "image/jpeg,image/png,image/webp";

const CHECK_MS = 1500;
// After this many the screen says that it takes longer.
const CHECKS = 40;
// Half an hour: longer than every attempt of the server.
const MAX_CHECKS = 1200;

type Body = components["schemas"]["UploadRequest"];

function paths(client: ApiClient, target: UploadTarget, api: MenuApiKind, rid: string) {
  const params = { path: { rid } };
  const one = (aid: string) => ({ params: { path: { rid, aid } } });
  if (target === "menu" && api === "restaurant") {
    // The restaurant's own files have a purpose and paths of their own (D-202).
    return {
      purpose: "menu_source_own" as const,
      request: (body: Body) =>
        client.POST("/api/restaurants/{rid}/menu-import-files", { params, body }),
      complete: (aid: string) =>
        client.POST("/api/restaurants/{rid}/menu-import-files/{aid}/complete", one(aid)),
      read: (aid: string) => client.GET("/api/restaurants/{rid}/menu-import-files/{aid}", one(aid)),
    };
  }
  if (target === "menu") {
    return {
      purpose: "menu_source" as const,
      request: (body: Body) =>
        client.POST("/api/admin/restaurants/{rid}/uploads", { params, body }),
      complete: (aid: string) =>
        client.POST("/api/admin/restaurants/{rid}/uploads/{aid}/complete", one(aid)),
      read: (aid: string) => client.GET("/api/admin/restaurants/{rid}/uploads/{aid}", one(aid)),
    };
  }
  if (target === "proof") {
    return {
      purpose: "change_request_proof" as const,
      request: (body: Body) =>
        client.POST("/api/admin/restaurants/{rid}/change-requests/uploads", { params, body }),
      complete: (aid: string) =>
        client.POST(
          "/api/admin/restaurants/{rid}/change-requests/uploads/{aid}/complete",
          one(aid),
        ),
      read: (aid: string) =>
        client.GET("/api/admin/restaurants/{rid}/change-requests/uploads/{aid}", one(aid)),
    };
  }
  const admin = api === "admin";
  if (target === "logo" || target === "cover") {
    return {
      purpose: target,
      request: (body: Body) =>
        admin
          ? client.POST("/api/admin/restaurants/{rid}/branding/uploads", { params, body })
          : client.POST("/api/restaurants/{rid}/branding/uploads", { params, body }),
      complete: (aid: string) =>
        admin
          ? client.POST("/api/admin/restaurants/{rid}/branding/uploads/{aid}/complete", one(aid))
          : client.POST("/api/restaurants/{rid}/branding/uploads/{aid}/complete", one(aid)),
      read: (aid: string) =>
        admin
          ? client.GET("/api/admin/restaurants/{rid}/branding/uploads/{aid}", one(aid))
          : client.GET("/api/restaurants/{rid}/branding/uploads/{aid}", one(aid)),
    };
  }
  return {
    purpose: "dish_photo" as const,
    request: (body: Body) =>
      admin
        ? client.POST("/api/admin/restaurants/{rid}/photos/uploads", { params, body })
        : client.POST("/api/restaurants/{rid}/photos/uploads", { params, body }),
    complete: (aid: string) =>
      admin
        ? client.POST("/api/admin/restaurants/{rid}/photos/uploads/{aid}/complete", one(aid))
        : client.POST("/api/restaurants/{rid}/photos/uploads/{aid}/complete", one(aid)),
    read: (aid: string) =>
      admin
        ? client.GET("/api/admin/restaurants/{rid}/photos/uploads/{aid}", one(aid))
        : client.GET("/api/restaurants/{rid}/photos/uploads/{aid}", one(aid)),
  };
}

// Sends a file to private storage with the signed form of its upload. No cookie goes along.
async function sendFile(
  url: string,
  fields: Record<string, string>,
  file: File,
  signal: AbortSignal | undefined,
): Promise<boolean> {
  const form = new FormData();
  for (const [name, value] of Object.entries(fields)) form.append(name, value);
  form.append("file", file);
  const answer = await fetch(url, {
    method: "POST",
    body: form,
    credentials: "omit",
    ...(signal ? { signal } : {}),
  });
  return answer.ok;
}

// Uploads one file and waits for the server's check of it. It never throws.
export function uploadFile(
  client: ApiClient,
  target: UploadTarget,
  api: MenuApiKind,
  rid: string,
  file: File,
  on: UploadHooks,
): Promise<UploadResult> {
  const run = send(client, target, api, rid, file, on);
  const { signal } = on;
  if (!signal) return run;
  // A request that never answers does not hold up an upload that was ended.
  return Promise.race([
    run,
    new Promise<UploadResult>((resolve) => {
      const stop = () => resolve({ ok: false, code: "stopped" });
      if (signal.aborted) stop();
      else signal.addEventListener("abort", stop, { once: true });
    }),
  ]);
}

async function send(
  client: ApiClient,
  target: UploadTarget,
  api: MenuApiKind,
  rid: string,
  file: File,
  on: UploadHooks,
): Promise<UploadResult> {
  const fail = (code: string): UploadResult => ({ ok: false, code });
  if (/\.hei[cf]$/i.test(file.name) || /^image\/hei[cf]/.test(file.type)) {
    return fail("heic_not_supported");
  }
  try {
    const calls = paths(client, target, api, rid);
    const asked = outcome(
      await calls.request({
        purpose: calls.purpose,
        filename: file.name,
        // The server refuses a type it does not take, and says why.
        content_type: (file.type || "application/octet-stream") as Body["content_type"],
        byte_size: file.size,
      }),
    );
    if (!asked.ok || !asked.data) {
      if (
        asked.code === "photo_limit" ||
        asked.code === "branding_upload_limit" ||
        asked.code === "menu_file_limit"
      ) {
        return fail(asked.code);
      }
      const code = asked.errors?.["content_type"] ?? asked.errors?.["byte_size"];
      if (code === "heic_not_supported" || code === "too_large") return fail(code);
      return fail(code === "unsupported" ? "wrong_type" : "upload_failed");
    }
    const { asset_id: asset, url, fields } = asked.data;
    if (on.signal?.aborted) return fail("stopped");
    if (!(await sendFile(url, fields, file, on.signal))) return fail("upload_failed");
    if (!outcome(await calls.complete(asset)).ok) return fail("upload_failed");
    on.checking();
    // The server gives every upload a result; it may wait for other files first.
    for (let i = 0; i < MAX_CHECKS; i++) {
      if (on.stopped()) return fail("stopped");
      // A lost answer is asked for again; a refused one is not.
      const answer = await calls
        .read(asset)
        .then(outcome)
        .catch(() => null);
      if (answer && !answer.ok && answer.status < 500 && answer.status !== 429) {
        return fail("upload_failed");
      }
      if (answer?.data?.state === "valid") {
        return { ok: true, asset, pages: answer.data.page_count };
      }
      if (answer?.data?.state === "rejected") {
        return fail(answer.data.rejection_reason ?? "unreadable");
      }
      if (i === CHECKS) on.slow?.();
      await new Promise((resolve) => setTimeout(resolve, CHECK_MS));
    }
    return fail("upload_failed");
  } catch {
    return fail("upload_failed");
  }
}

const PICTURE_ERRORS: Record<string, MessageKey> = {
  heic_not_supported: "upload.error.heic",
  too_large: "upload.error.too_large",
  wrong_type: "upload.error.wrong_type",
  too_many_pixels: "upload.error.too_many_pixels",
  unreadable: "upload.error.unreadable",
  photo_limit: "upload.error.photo_limit",
  branding_upload_limit: "upload.error.branding_upload_limit",
};

// The message for a dish photo or screenshot that did not upload.
export function uploadErrorKey(code: string): MessageKey {
  return PICTURE_ERRORS[code] ?? "upload.error.failed";
}
