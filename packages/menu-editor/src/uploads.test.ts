import { afterEach, describe, expect, it, vi } from "vitest";
import { problem, scripted } from "@menuly/auth-ui/testing";
import { uploadErrorKey, uploadFile } from "./uploads";
import { adminBase, base, id, rid } from "./fixtures";

// Values are placeholders; the storage POST is the stubbed global fetch.
const asset = id(900);
const signed = {
  status: 201,
  body: { asset_id: asset, url: "https://files.example.test/", fields: { key: "k" } },
};
const state = (s: string, over: object = {}) => ({
  body: { asset_id: asset, state: s, rejection_reason: null, page_count: null, ...over },
});
const storage = (status = 204) =>
  vi.stubGlobal("fetch", async () => new Response(null, { status }));
const jpeg = () => new File(["x"], "dish.jpg", { type: "image/jpeg" });
const on = () => ({ checking: vi.fn(), stopped: () => false });

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("uploadFile", () => {
  it.each([
    ["menu", "admin", `${adminBase}/uploads`, "menu_source"],
    ["photo", "restaurant", `${base}/photos/uploads`, "dish_photo"],
    ["photo", "admin", `${adminBase}/photos/uploads`, "dish_photo"],
    ["proof", "admin", `${adminBase}/change-requests/uploads`, "change_request_proof"],
  ] as const)("uses the %s paths of the %s routes", async (target, api, path, purpose) => {
    storage();
    const { client, seen } = scripted({
      [`POST ${path}`]: signed,
      [`POST ${path}/${asset}/complete`]: { status: 202 },
      [`GET ${path}/${asset}`]: state("valid"),
    });
    const hooks = on();
    expect(await uploadFile(client, target, api, rid, jpeg(), hooks)).toEqual({
      ok: true,
      asset,
      pages: null,
    });
    expect(hooks.checking).toHaveBeenCalledTimes(1);
    expect(seen[0]?.body).toEqual({
      purpose,
      filename: "dish.jpg",
      content_type: "image/jpeg",
      byte_size: 1,
    });
  });

  const PHOTOS = `${base}/photos/uploads`;
  const go = async (routes: Parameters<typeof scripted>[0], file = jpeg(), hooks = on()) => {
    const { client, seen } = scripted(routes);
    return { seen, result: await uploadFile(client, "photo", "restaurant", rid, file, hooks) };
  };

  it.each([
    ["IMG_1.HEIC", "image/heic"],
    ["IMG_1.heif", ""],
  ])("refuses %s before sending anything", async (name, type) => {
    const { seen, result } = await go({}, new File(["x"], name, { type }));
    expect(result).toEqual({ ok: false, code: "heic_not_supported" });
    expect(seen).toEqual([]);
  });

  it.each([
    [{ content_type: "unsupported" }, "wrong_type"],
    [{ byte_size: "too_large" }, "too_large"],
    [{ content_type: "heic_not_supported" }, "heic_not_supported"],
    [{ purpose: "invalid" }, "upload_failed"],
  ])("names what the server refused: %o", async (errors, code) => {
    const { result } = await go({ [`POST ${PHOTOS}`]: problem(422, "validation", errors) });
    expect(result).toEqual({ ok: false, code });
  });

  it("says that the restaurant reached its limit of photos", async () => {
    const { seen, result } = await go({ [`POST ${PHOTOS}`]: problem(429, "photo_limit") });
    expect(result).toEqual({ ok: false, code: "photo_limit" });
    expect(uploadErrorKey("photo_limit")).toBe("upload.error.photo_limit");
    expect(seen).toHaveLength(1);
  });

  it("fails when the storage does not take the file", async () => {
    storage(403);
    const { result } = await go({ [`POST ${PHOTOS}`]: signed });
    expect(result).toEqual({ ok: false, code: "upload_failed" });
  });

  it("fails when the connection drops", async () => {
    vi.stubGlobal("fetch", async () => {
      throw new TypeError("network");
    });
    const { result } = await go({ [`POST ${PHOTOS}`]: signed });
    expect(result).toEqual({ ok: false, code: "upload_failed" });
  });

  it("gives the reason of a refused file", async () => {
    storage();
    const { result } = await go({
      [`POST ${PHOTOS}`]: signed,
      [`POST ${PHOTOS}/${asset}/complete`]: { status: 202 },
      [`GET ${PHOTOS}/${asset}`]: state("rejected", { rejection_reason: "too_many_pixels" }),
    });
    expect(result).toEqual({ ok: false, code: "too_many_pixels" });
  });

  it("waits for the check, asking again after a lost answer", async () => {
    vi.useFakeTimers();
    storage();
    let asked = 0;
    const hooks = { checking: vi.fn(), stopped: () => false, slow: vi.fn() };
    const done = go(
      {
        [`POST ${PHOTOS}`]: signed,
        [`POST ${PHOTOS}/${asset}/complete`]: { status: 202 },
        [`GET ${PHOTOS}/${asset}`]: () => {
          asked++;
          if (asked === 1) return problem(503, "unavailable");
          return asked < 45 ? state("pending") : state("valid");
        },
      },
      jpeg(),
      hooks,
    );
    await vi.advanceTimersByTimeAsync(70_000);
    expect((await done).result).toEqual({ ok: true, asset, pages: null });
    expect(hooks.slow).toHaveBeenCalledTimes(1);
  });

  it("stops asking when the file is no longer wanted", async () => {
    storage();
    const { seen, result } = await go(
      { [`POST ${PHOTOS}`]: signed, [`POST ${PHOTOS}/${asset}/complete`]: { status: 202 } },
      jpeg(),
      { checking: vi.fn(), stopped: () => true },
    );
    expect(result).toEqual({ ok: false, code: "stopped" });
    expect(seen.filter((r) => r.method === "GET")).toEqual([]);
  });
});
