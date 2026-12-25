import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { ItemForm } from "./ItemForm";
import { useChangeRequest } from "./useChangeRequest";
import { renderForm } from "./testForm";
import type { Routes } from "./testForm";
import {
  adminBase,
  adminSession,
  base,
  id,
  item,
  menu,
  OWNER_CAPS,
  rid,
  session,
  STAFF_CAPS,
} from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

const OWNER = [...OWNER_CAPS, "photos.supplied.upload", "photos.approve", "photos.rights.confirm"];
const TEAM = [
  "restaurants.draft.edit",
  "restaurants.photos.upload",
  "restaurants.photos.rights_record",
];
const asset = id(900);
const original = id(901);
const shown = id(700);

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
  URL.createObjectURL = vi.fn(() => "blob:local");
  URL.revokeObjectURL = vi.fn();
  vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Photo = { id: string; state: string; comment: string | null };
const approvedPhoto: Photo = { id: shown, state: "approved", comment: null };

// The menu with the dosa showing `photo`.
function withPhoto(photo: Photo | null, onboarding = "open") {
  const m = menu({ onboarding });
  for (const category of m.categories) {
    for (const i of category.items as { id: string; photo?: Photo | null }[]) {
      i.photo = i.id === item.dosa ? photo : null;
    }
  }
  return m;
}

// The upload routes of one side: the asset is `asset`, then `original`.
function uploads(prefix: string, check: () => Reply = () => valid(asset)): Routes {
  let asked = 0;
  return {
    [`POST ${prefix}/photos/uploads`]: () => ({
      status: 201,
      body: {
        asset_id: asked++ === 0 ? asset : original,
        url: "https://files.example.test/",
        fields: { key: "k" },
      },
    }),
    [`POST ${prefix}/photos/uploads/${asset}/complete`]: { status: 202 },
    [`POST ${prefix}/photos/uploads/${original}/complete`]: { status: 202 },
    [`GET ${prefix}/photos/uploads/${asset}`]: check,
    [`GET ${prefix}/photos/uploads/${original}`]: () => valid(original),
  };
}
const valid = (a: string): Reply => ({
  body: { asset_id: a, state: "valid", rejection_reason: null, page_count: null },
});

const saved = (state = "approved"): Reply => ({
  body: {
    revision_id: "r",
    revision_no: 2,
    version: 1,
    state,
    content: menu().categories[0]?.items[0]?.draft?.content,
    provenance: {},
  },
});
const revisions = (prefix: string) => `${prefix}/items/${item.dosa}/revisions`;

function owner(routes: Routes, photo: Photo | null = null) {
  return renderForm(
    { ...uploads(base), ...routes },
    { itemId: item.dosa, caps: OWNER, menuBody: withPhoto(photo) },
  );
}

const jpeg = () => new File(["x"], "dosa.jpg", { type: "image/jpeg" });
const pick = async (label: string, file = jpeg()) =>
  fireEvent.change(await screen.findByLabelText(label), { target: { files: [file] } });
const save = () => screen.getByRole("button", { name: "Save" }) as HTMLButtonElement;
const posted = (seen: { method: string; path: string; body: unknown }[], path: string) =>
  seen.filter((r) => r.method === "POST" && r.path === path).map((r) => r.body);
const ready = () => waitFor(() => expect(save().disabled).toBe(false));

describe("photo on the dish page", () => {
  it("shows a picked file at once, keeps Save off while it uploads and is checked", async () => {
    let done = false;
    owner(
      uploads(base, () => (done ? valid(asset) : { body: { asset_id: asset, state: "pending" } })),
    );
    await screen.findByRole("button", { name: "Save" });
    await pick(en["photo.add"]);
    const picture = screen.getByRole("img", { name: "Photo of Masala Dosa" });
    expect(picture.getAttribute("src")).toBe("blob:local");
    expect(save().disabled).toBe(true);
    expect(screen.getByText(en["photo.wait"])).toBeDefined();
    expect(await screen.findByText(en["upload.checking"])).toBeDefined();
    done = true;
    await ready();
    expect(screen.queryByText(en["photo.wait"])).toBeNull();
  });

  it("takes a file picked the moment the field appears", async () => {
    owner({});
    // Outside act, as in a browser: the field is there before React has run its effects.
    const global = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean | undefined };
    const before = global.IS_REACT_ACT_ENVIRONMENT;
    global.IS_REACT_ACT_ENVIRONMENT = false;
    try {
      const input = await new Promise<HTMLInputElement>((resolve) => {
        new MutationObserver((_, observer) => {
          const found = screen.queryByLabelText(en["photo.add"]);
          if (!found) return;
          observer.disconnect();
          resolve(found as HTMLInputElement);
        }).observe(document.body, { childList: true, subtree: true });
      });
      Object.defineProperty(input, "files", { value: [jpeg()] });
      input.dispatchEvent(new Event("change", { bubbles: true }));
    } finally {
      global.IS_REACT_ACT_ENVIRONMENT = before;
    }
    expect(await screen.findByText(en["upload.ready"])).toBeDefined();
  });

  it("asks for the tick before anything is sent, then sends it with replaces", async () => {
    const seen = owner({ [`POST ${revisions(base)}`]: saved() }, approvedPhoto);
    const picture = await screen.findByRole("img", { name: "Photo of Masala Dosa" });
    expect(picture.getAttribute("src")).toBe(`${base}/photo-versions/${shown}/image?w=640`);
    await pick(en["photo.change"]);
    await ready();
    fireEvent.click(save());
    const tick = screen.getByRole("checkbox", { name: en["photo.tick_one"] });
    expect(screen.getByText(en["photo.error.tick"])).toBeDefined();
    expect(posted(seen, revisions(base))).toEqual([]);
    fireEvent.click(tick);
    fireEvent.click(save());
    expect(await screen.findByText(en["save.not_live"])).toBeDefined();
    expect(posted(seen, revisions(base))[0]).toMatchObject({
      photo: { replaces: shown, asset_id: asset, confirmed: true },
    });
    // The page reads the dish again, so it shows the text's real state.
    await waitFor(() => expect(seen.filter((r) => r.path === `${base}/menu`)).toHaveLength(2));
  });

  it("sends no photo when nothing about it changed", async () => {
    const seen = owner({ [`POST ${revisions(base)}`]: saved("draft") }, approvedPhoto);
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    await screen.findByText(en["item.saved"]);
    expect(posted(seen, revisions(base))[0]).not.toHaveProperty("photo");
  });

  it("removes the photo, and can undo before Save", async () => {
    const seen = owner({ [`POST ${revisions(base)}`]: saved() }, approvedPhoto);
    fireEvent.click(await screen.findByRole("button", { name: en["photo.remove"] }));
    expect(screen.queryByRole("img", { name: "Photo of Masala Dosa" })).toBeNull();
    expect(screen.getByText(en["photo.removing"])).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: en["photo.undo"] }));
    expect(screen.getByRole("img", { name: "Photo of Masala Dosa" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: en["photo.remove"] }));
    fireEvent.click(save());
    await screen.findByText(en["save.not_live"]);
    expect(posted(seen, revisions(base))[0]).toMatchObject({
      photo: { replaces: shown, asset_id: null },
    });
  });

  it("offers Try again with the same file after a failed upload", async () => {
    let storage = 500;
    const sent: unknown[] = [];
    vi.stubGlobal("fetch", async (_url: string, init: { body: FormData }) => {
      sent.push(init.body.get("file"));
      return new Response(null, { status: storage });
    });
    owner({});
    await screen.findByRole("button", { name: "Save" });
    const file = jpeg();
    await pick(en["photo.add"], file);
    expect(await screen.findByText(en["upload.error.failed"])).toBeDefined();
    fireEvent.click(save());
    expect(screen.getByText(en["photo.error.failed_pick"])).toBeDefined();
    storage = 204;
    fireEvent.click(screen.getByRole("button", { name: en["upload.try_again"] }));
    expect(await screen.findByRole("checkbox", { name: en["photo.tick_one"] })).toBeDefined();
    await ready();
    expect(screen.queryByText(en["upload.error.failed"])).toBeNull();
    expect(sent).toHaveLength(2);
    expect((sent[1] as File).name).toBe(file.name);
  });

  it("refuses a HEIC file without an upload, and the file can be dropped", async () => {
    const seen = owner({});
    await screen.findByRole("button", { name: "Save" });
    await pick(en["photo.add"], new File(["x"], "IMG_1.HEIC", { type: "image/heic" }));
    expect(
      await screen.findByText(
        "This photo format is not supported. Upload it from your iPhone, or save it as JPEG first.",
      ),
    ).toBeDefined();
    expect(seen.filter((r) => r.method === "POST")).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: en["photo.discard"] }));
    expect(screen.queryByRole("img", { name: "Photo of Masala Dosa" })).toBeNull();
    await ready();
  });

  it("stops asking about a file that is dropped", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const seen = owner(uploads(base, () => ({ body: { asset_id: asset, state: "pending" } })));
      await screen.findByRole("button", { name: "Save" });
      await pick(en["photo.add"]);
      await screen.findByText(en["upload.checking"]);
      fireEvent.click(screen.getByRole("button", { name: en["photo.discard"] }));
      await vi.advanceTimersByTimeAsync(2000);
      const asked = () => seen.filter((r) => r.path.endsWith(`/photos/uploads/${asset}`)).length;
      const before = asked();
      await vi.advanceTimersByTimeAsync(10_000);
      expect(asked()).toBe(before);
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps what was typed when the photo changed meanwhile, and shows theirs", async () => {
    const theirs = id(701);
    let body = withPhoto(approvedPhoto);
    const seen = renderForm(
      {
        ...uploads(base),
        [`GET ${base}/menu`]: () => ({ body }),
        [`POST ${revisions(base)}`]: (s) => {
          const photo = (s.body as { photo: { replaces: string } }).photo;
          if (photo.replaces === theirs) return saved();
          body = withPhoto({ id: theirs, state: "approved", comment: null });
          return problem(409, "photo_changed", { "photo.replaces": "changed" });
        },
      },
      { itemId: item.dosa, caps: OWNER },
    );
    await pick(en["photo.change"]);
    fireEvent.change(screen.getByLabelText("Description"), { target: { value: "Crisp" } });
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.changed"])).toBeDefined();
    const pictures = screen.getAllByRole("img", { name: "Photo of Masala Dosa" });
    expect(pictures.map((p) => p.getAttribute("src"))).toEqual([
      "blob:local",
      `${base}/photo-versions/${theirs}/image?w=640`,
    ]);
    expect(screen.getByText(en["photo.theirs"])).toBeDefined();
    expect(screen.getByText(en["photo.yours"])).toBeDefined();
    expect((screen.getByLabelText("Description") as HTMLTextAreaElement).value).toBe("Crisp");
    expect(
      (screen.getByRole("checkbox", { name: en["photo.tick_one"] }) as HTMLInputElement).checked,
    ).toBe(true);
    await ready();
    fireEvent.click(save());
    await screen.findByText(en["save.not_live"]);
    expect(posted(seen, revisions(base))[1]).toMatchObject({
      photo: { replaces: theirs, asset_id: asset },
    });
  });

  // The dosa's photo becomes `after` while the form is open.
  const conflicting = (after: Photo | null) => {
    let body = withPhoto(approvedPhoto);
    return renderForm(
      {
        ...uploads(base),
        [`GET ${base}/menu`]: () => ({ body }),
        [`POST ${revisions(base)}`]: (s) => {
          const photo = (s.body as { photo?: { replaces: string | null } }).photo;
          if (!photo || photo.replaces === (after?.id ?? null)) return saved();
          body = withPhoto(after);
          return problem(409, "photo_changed", { "photo.replaces": "changed" });
        },
      },
      { itemId: item.dosa, caps: OWNER },
    );
  };
  const theirPhoto = { id: id(701), state: "approved", comment: null };

  it("asks for a removal again after their photo is shown", async () => {
    const seen = conflicting(theirPhoto);
    fireEvent.click(await screen.findByRole("button", { name: en["photo.remove"] }));
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.changed_remove"])).toBeDefined();
    expect(screen.queryByText(en["photo.removing"])).toBeNull();
    expect(screen.getByRole("img", { name: "Photo of Masala Dosa" }).getAttribute("src")).toContain(
      theirPhoto.id,
    );
    await ready();
    fireEvent.click(save());
    await screen.findByText(en["save.not_live"]);
    expect(posted(seen, revisions(base))[1]).not.toHaveProperty("photo");
  });

  it("says that the photo was already removed", async () => {
    conflicting(null);
    fireEvent.click(await screen.findByRole("button", { name: en["photo.remove"] }));
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.already_removed"])).toBeDefined();
    expect(screen.queryByRole("img", { name: "Photo of Masala Dosa" })).toBeNull();
  });

  it("says that the photo was removed while a new one was picked", async () => {
    conflicting(null);
    await pick(en["photo.change"]);
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.changed_removed"])).toBeDefined();
  });

  it("drops the conflict message once the file it spoke of is not used", async () => {
    conflicting(theirPhoto);
    await pick(en["photo.change"]);
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    await screen.findByText(en["photo.error.changed"]);
    fireEvent.click(screen.getByRole("button", { name: en["photo.discard"] }));
    expect(screen.queryByText(en["photo.error.changed"])).toBeNull();
  });

  it("drops the conflict message once Remove is pressed again", async () => {
    conflicting(theirPhoto);
    fireEvent.click(await screen.findByRole("button", { name: en["photo.remove"] }));
    fireEvent.click(save());
    await screen.findByText(en["photo.error.changed_remove"]);
    await ready();
    fireEvent.click(screen.getByRole("button", { name: en["photo.remove"] }));
    expect(screen.queryByText(en["photo.error.changed_remove"])).toBeNull();
    expect(screen.getByText(en["photo.removing"])).toBeDefined();
  });

  it("keeps their photo in sight when the next Save fails for another reason", async () => {
    let body = withPhoto(approvedPhoto);
    let posts = 0;
    renderForm(
      {
        ...uploads(base),
        [`GET ${base}/menu`]: () => ({ body }),
        [`POST ${revisions(base)}`]: () => {
          if (posts++ > 0) return problem(500, "internal");
          body = withPhoto(theirPhoto);
          return problem(409, "photo_changed", { "photo.replaces": "changed" });
        },
      },
      { itemId: item.dosa, caps: OWNER },
    );
    await pick(en["photo.change"]);
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    await screen.findByText(en["photo.error.changed"]);
    await ready();
    fireEvent.click(save());
    await screen.findByText(en["auth.error.generic"]);
    expect(screen.getByText(en["photo.theirs"])).toBeDefined();
  });

  // The error a control is tied to.
  const errorOf = (control: HTMLElement) =>
    document.getElementById(control.getAttribute("aria-describedby") ?? "")?.textContent;

  it("ties the missing tick to its box and moves there", async () => {
    owner({});
    await pick(en["photo.add"]);
    await ready();
    fireEvent.click(save());
    const tick = screen.getByRole("checkbox", { name: en["photo.tick_one"] });
    expect(tick.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(tick)).toBe(en["photo.error.tick"]);
    await waitFor(() => expect(document.activeElement).toBe(tick));
    fireEvent.click(tick);
    expect(tick.getAttribute("aria-invalid")).toBeNull();
  });

  it("ties the server's file error to the file input and moves there", async () => {
    owner({
      [`POST ${revisions(base)}`]: problem(422, "validation", { "photo.asset_id": "not_ready" }),
    });
    await pick(en["photo.add"]);
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    const input = screen.getByLabelText(en["photo.add"]);
    await waitFor(() => expect(document.activeElement).toBe(input));
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(input)).toBe(en["photo.error.not_ready"]);
    // The message belongs to that file.
    fireEvent.click(screen.getByRole("button", { name: en["photo.discard"] }));
    expect(screen.queryByText(en["photo.error.not_ready"])).toBeNull();
  });

  it("forgets a failed file's messages once it is dropped, and keeps the tick on Try again", async () => {
    let storage = 204;
    vi.stubGlobal("fetch", async () => new Response(null, { status: storage }));
    owner({});
    await screen.findByRole("button", { name: "Save" });
    storage = 500;
    await pick(en["photo.add"]);
    const input = screen.getByLabelText(en["photo.add"]);
    await screen.findByText(en["upload.error.failed"]);
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(input)).toBe(en["upload.error.failed"]);
    fireEvent.click(screen.getByRole("checkbox", { name: en["photo.tick_one"] }));
    fireEvent.click(save());
    expect(screen.getByText(en["photo.error.failed_pick"])).toBeDefined();
    await waitFor(() => expect(document.activeElement).toBe(input));
    storage = 204;
    const again = screen.getByRole("button", { name: en["upload.try_again"] });
    again.focus();
    fireEvent.click(again);
    expect(document.activeElement).toBe(input);
    expect(screen.queryByText(en["photo.error.failed_pick"])).toBeNull();
    expect(await screen.findByText(en["upload.ready"])).toBeDefined();
    expect(
      (screen.getByRole("checkbox", { name: en["photo.tick_one"] }) as HTMLInputElement).checked,
    ).toBe(true);
  });

  it("has its status in place before a file is picked, and says when it is ready", async () => {
    owner({});
    const input = await screen.findByLabelText(en["photo.add"]);
    const status = input.parentElement?.querySelector('[role="status"]');
    expect(status?.textContent).toBe("");
    await pick(en["photo.add"]);
    await waitFor(() => expect(status?.textContent).toBe(en["upload.ready"]));
  });

  it("does not mark the saved photo for removal on a double click", async () => {
    owner({}, approvedPhoto);
    await pick(en["photo.change"]);
    const discard = screen.getByRole("button", { name: en["photo.discard"] });
    fireEvent.click(discard);
    fireEvent.click(discard);
    expect(screen.queryByText(en["photo.removing"])).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: en["photo.remove"] }), { detail: 2 });
    expect(screen.queryByText(en["photo.removing"])).toBeNull();
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:local");
  });

  it("keeps Save off until the dish is read again", async () => {
    let reads = 0;
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    const { client } = scripted({
      "GET /api/auth/session": session(OWNER),
      [`GET ${base}/menu`]: () => (reads++, { body: withPhoto(approvedPhoto) }),
      [`POST ${revisions(base)}`]: saved(),
    });
    const get = client.GET.bind(client);
    client.GET = (async (path: string, init: never) => {
      const answer = await get(path as never, init);
      if (path.endsWith("/menu") && reads > 1) await held;
      return answer;
    }) as unknown as typeof client.GET;
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <ItemForm rid={rid} api="restaurant" itemId={item.dosa} backTo="/menu" />
      </AuthGate>,
      "/",
    );
    fireEvent.click(await screen.findByRole("button", { name: en["photo.remove"] }));
    fireEvent.click(save());
    await waitFor(() => expect(reads).toBe(2));
    expect(save().disabled).toBe(true);
    release();
    await ready();
  });

  const pending = (a: string): Reply => ({ body: { asset_id: a, state: "pending" } });

  it("takes the second file when it is picked while the first is checked", async () => {
    const seen = owner({
      ...uploads(base, () => pending(asset)),
      [`POST ${revisions(base)}`]: saved(),
    });
    await screen.findByRole("button", { name: "Save" });
    await pick(en["photo.add"]);
    await screen.findByText(en["upload.checking"]);
    await pick(en["photo.add"], new File(["xy"], "second.jpg", { type: "image/jpeg" }));
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    await screen.findByText(en["save.not_live"]);
    expect(posted(seen, revisions(base))[0]).toMatchObject({ photo: { asset_id: original } });
  });

  it("stops asking when the page is left during an upload", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const seen = owner(uploads(base, () => pending(asset)));
      await screen.findByRole("button", { name: "Save" });
      await pick(en["photo.add"]);
      await screen.findByText(en["upload.checking"]);
      cleanup();
      await vi.advanceTimersByTimeAsync(2000);
      const before = seen.length;
      await vi.advanceTimersByTimeAsync(10_000);
      expect(seen.length).toBe(before);
    } finally {
      vi.useRealTimers();
    }
  });

  it("puts the server's photo errors at the photo", async () => {
    owner({
      [`POST ${revisions(base)}`]: problem(422, "validation", { "photo.asset_id": "not_ready" }),
    });
    await pick(en["photo.add"]);
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    await ready();
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.not_ready"])).toBeDefined();
    expect(screen.queryByText(en["item.error.invalid"])).toBeNull();
  });

  it("shows why a photo was sent back, and that one waits", async () => {
    owner({}, { id: shown, state: "changes_requested", comment: "Too dark" });
    expect(await screen.findByText(en["photo.changes_requested"])).toBeDefined();
    expect(screen.getByText("Too dark")).toBeDefined();
    cleanup();
    owner({}, { id: shown, state: "waiting", comment: null });
    expect(await screen.findByText(en["photo.waiting"])).toBeDefined();
  });

  it("has no photo field for someone without the photo rights, or for Staff", async () => {
    renderForm({}, { itemId: item.dosa, caps: OWNER_CAPS, menuBody: withPhoto(approvedPhoto) });
    await screen.findByRole("button", { name: "Save" });
    expect(screen.queryByLabelText(en["photo.change"])).toBeNull();
    cleanup();
    renderForm({}, { itemId: item.dosa, caps: STAFF_CAPS, menuBody: withPhoto(null) });
    await screen.findByText(en["item.error.forbidden"]);
    expect(screen.queryByLabelText(en["photo.add"])).toBeNull();
  });

  it("asks the restaurant for one tick only", async () => {
    owner({});
    await pick(en["photo.add"]);
    expect(await screen.findByRole("checkbox", { name: en["photo.tick_one"] })).toBeDefined();
    expect(screen.queryByText(en["photo.source"])).toBeNull();
    expect(screen.queryByLabelText(en["photo.original"])).toBeNull();
  });

  it("takes a photo with a new dish", async () => {
    const seen = renderForm(
      {
        ...uploads(base),
        [`POST ${base}/items`]: { status: 201, body: { id: id(99) } },
      },
      { caps: OWNER, menuBody: withPhoto(null) },
    );
    fireEvent.change(await screen.findByLabelText("Name"), { target: { value: "Idli" } });
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "30" },
    });
    await pick(en["photo.add"]);
    fireEvent.click(await screen.findByRole("checkbox", { name: en["photo.tick_one"] }));
    const create = screen.getByRole("button", { name: "Create item" }) as HTMLButtonElement;
    await waitFor(() => expect(create.disabled).toBe(false));
    fireEvent.click(create);
    await waitFor(() => expect(posted(seen, `${base}/items`)).toHaveLength(1));
    expect(posted(seen, `${base}/items`)[0]).toMatchObject({
      photo: { replaces: null, asset_id: asset, confirmed: true },
    });
  });
});

describe("the team's photo", () => {
  const request = {
    body: {
      change_requests: [
        {
          id: id(800),
          asked_by: "Asha",
          asked_via: "phone",
          asked_at: "2026-12-20T05:00:00Z",
          note: "",
          has_screenshot: true,
          recorded_at: "2026-12-20T05:00:00Z",
          expires_at: "2099-01-01T00:00:00Z",
        },
      ],
    },
  };
  const team = (onboarding: "open" | "ended", routes: Routes = {}) =>
    renderForm(
      {
        ...uploads(adminBase),
        [`POST ${revisions(adminBase)}`]: saved("draft"),
        [`GET ${adminBase}/change-requests/current`]: request,
        ...routes,
      },
      { itemId: item.dosa, api: "admin", caps: TEAM, menuBody: withPhoto(null, onboarding) },
    );
  const check = (name: string) => fireEvent.click(screen.getByRole("checkbox", { name }));
  const choose = (name: string) => fireEvent.click(screen.getByRole("radio", { name }));

  it("sends the source, the checklist and the photo as received", async () => {
    const seen = team("open");
    await pick(en["photo.add"]);
    await ready();
    fireEvent.click(save());
    expect(screen.getByText(en["photo.error.source"])).toBeDefined();
    choose(en["photo.source.restaurant_original"]);
    fireEvent.click(save());
    expect(screen.getByText(en["photo.error.checklist"])).toBeDefined();
    expect(posted(seen, revisions(adminBase))).toEqual([]);
    // During onboarding the restaurant approves the photo itself.
    expect(screen.queryByRole("checkbox", { name: en["photo.rights_one"] })).toBeNull();
    check(en["photo.check.actual_dish"]);
    check(en["photo.check.no_added_or_removed_ingredients"]);
    check(en["photo.check.no_portion_change"]);
    check(en["photo.check.no_material_change"]);
    await pick(en["photo.original"], new File(["xx"], "raw.jpg", { type: "image/jpeg" }));
    await ready();
    fireEvent.click(save());
    await waitFor(() => expect(posted(seen, revisions(adminBase))).toHaveLength(1));
    expect(posted(seen, revisions(adminBase))[0]).toMatchObject({
      photo: {
        replaces: null,
        asset_id: asset,
        original_asset_id: original,
        source: "restaurant_original",
        checklist: {
          actual_dish: true,
          no_added_or_removed_ingredients: true,
          no_portion_change: true,
          no_material_change: true,
        },
      },
    });
  });

  it("after onboarding asks that the restaurant confirmed its rights", async () => {
    const seen = team("ended");
    await screen.findByText(/Asked by Asha/);
    await pick(en["photo.add"]);
    await ready();
    choose(en["photo.source.restaurant_original"]);
    for (const point of [
      "actual_dish",
      "no_added_or_removed_ingredients",
      "no_portion_change",
      "no_material_change",
    ] as const) {
      check(en[`photo.check.${point}`]);
    }
    fireEvent.click(save());
    expect(screen.getByText(en["photo.error.tick"])).toBeDefined();
    check(en["photo.rights_one"]);
    fireEvent.click(save());
    await waitFor(() => expect(posted(seen, revisions(adminBase))).toHaveLength(1));
    expect(posted(seen, revisions(adminBase))[0]).toMatchObject({ photo: { confirmed: true } });
  });

  it("an AI image has its own checklist and no rights tick", async () => {
    const seen = team("ended", {
      [`POST ${revisions(adminBase)}`]: problem(409, "photo_original_exists", {
        "photo.item_id": "original",
      }),
    });
    await screen.findByText(/Asked by Asha/);
    await pick(en["photo.add"]);
    await ready();
    choose(en["photo.source.ai_generated"]);
    expect(screen.queryByRole("checkbox", { name: en["photo.rights_one"] })).toBeNull();
    check(en["photo.check.matches_description"]);
    check(en["photo.check.no_absent_ingredients"]);
    check(en["photo.check.resembles_actual_dish"]);
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.original_exists"])).toBeDefined();
    expect(posted(seen, revisions(adminBase))[0]).toMatchObject({
      photo: {
        source: "ai_generated",
        checklist: {
          matches_description: true,
          no_absent_ingredients: true,
          resembles_actual_dish: true,
        },
      },
    });
  });

  it("forgets the photo as received when the photo changes", async () => {
    team("open");
    await pick(en["photo.add"]);
    await ready();
    await pick(en["photo.original"], new File(["xx"], "raw.jpg", { type: "image/jpeg" }));
    await screen.findByText("raw.jpg");
    await pick(en["photo.add"], new File(["xy"], "other.jpg", { type: "image/jpeg" }));
    expect(screen.queryByText("raw.jpg")).toBeNull();
  });

  it("says Saved and reads the dish again when the text kept its state", async () => {
    const seen = team("open", { [`POST ${revisions(adminBase)}`]: saved("changes_requested") });
    await pick(en["photo.add"]);
    await ready();
    choose(en["photo.source.ai_generated"]);
    check(en["photo.check.matches_description"]);
    check(en["photo.check.no_absent_ingredients"]);
    check(en["photo.check.resembles_actual_dish"]);
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.saved"])).toBeDefined();
    await waitFor(() => expect(seen.filter((r) => r.path === `${adminBase}/menu`)).toHaveLength(2));
  });

  it("lets the file as sent be dropped by itself", async () => {
    const seen = team("open");
    await pick(en["photo.add"]);
    await ready();
    choose(en["photo.source.restaurant_original"]);
    check(en["photo.check.actual_dish"]);
    check(en["photo.check.no_added_or_removed_ingredients"]);
    check(en["photo.check.no_portion_change"]);
    check(en["photo.check.no_material_change"]);
    await pick(en["photo.original"], new File(["x"], "raw.heic", { type: "image/heic" }));
    fireEvent.click(await screen.findByRole("button", { name: en["photo.discard_original"] }));
    expect(screen.queryByText("raw.heic")).toBeNull();
    expect(document.activeElement).toBe(screen.getByLabelText(en["photo.original"]));
    fireEvent.click(save());
    await waitFor(() => expect(posted(seen, revisions(adminBase))).toHaveLength(1));
    expect(posted(seen, revisions(adminBase))[0]).not.toHaveProperty("photo.original_asset_id");
  });

  it("ties the source and the checklist to their controls", async () => {
    team("open");
    await pick(en["photo.add"]);
    await ready();
    fireEvent.click(save());
    const source = screen.getByRole("radio", { name: en["photo.source.restaurant_original"] });
    expect(source.getAttribute("aria-invalid")).toBe("true");
    expect(
      document.getElementById(source.getAttribute("aria-describedby") ?? "")?.textContent,
    ).toBe(en["photo.error.source"]);
    await waitFor(() => expect(document.activeElement).toBe(source));
    choose(en["photo.source.restaurant_original"]);
    fireEvent.click(save());
    const point = screen.getByRole("checkbox", { name: en["photo.check.actual_dish"] });
    expect(point.getAttribute("aria-invalid")).toBe("true");
    expect(document.getElementById(point.getAttribute("aria-describedby") ?? "")?.textContent).toBe(
      en["photo.error.checklist"],
    );
    await waitFor(() => expect(document.activeElement).toBe(point));
  });

  it("asks for the tick again for another file", async () => {
    team("open");
    await pick(en["photo.add"]);
    await ready();
    choose(en["photo.source.restaurant_original"]);
    await pick(en["photo.add"], new File(["xy"], "other.jpg", { type: "image/jpeg" }));
    expect(
      (
        screen.getByRole("radio", {
          name: en["photo.source.restaurant_original"],
        }) as HTMLInputElement
      ).checked,
    ).toBe(false);
  });
});

describe("screenshot in the restaurant's request", () => {
  const PROOF = `${adminBase}/change-requests/uploads`;
  function Bar() {
    return <>{useChangeRequest("admin", rid, "ended").bar}</>;
  }
  const show = (routes: Record<string, Reply | ((seen: { body: unknown }) => Reply)>) => {
    const { client, seen } = scripted({
      "GET /api/auth/session": adminSession(TEAM),
      [`GET ${adminBase}/change-requests/current`]: { body: { change_requests: [] } },
      [`POST ${PROOF}`]: {
        status: 201,
        body: { asset_id: asset, url: "https://files.example.test/", fields: { key: "k" } },
      },
      [`POST ${PROOF}/${asset}/complete`]: { status: 202 },
      [`GET ${PROOF}/${asset}`]: valid(asset),
      ...routes,
    });
    renderAt(
      <AuthGate app="admin" client={client}>
        <Bar />
      </AuthGate>,
      "/",
    );
    return seen;
  };
  const fill = async () => {
    fireEvent.change(await screen.findByLabelText("Who asked"), { target: { value: "Asha" } });
    fireEvent.change(screen.getByLabelText("When they asked (India time)"), {
      target: { value: "2026-12-20T10:00" },
    });
  };
  const record = () =>
    screen.getByRole("button", { name: "Record the request" }) as HTMLButtonElement;
  const REQUESTS = `${adminBase}/change-requests`;

  it("records a request with a screenshot and no note", async () => {
    const seen = show({
      [`POST ${REQUESTS}`]: {
        status: 201,
        body: { id: id(800), asked_by: "Asha", expires_at: "2099-01-01T00:00:00Z" },
      },
    });
    await fill();
    fireEvent.click(record());
    expect(screen.getByText(en["change_request.error.incomplete"])).toBeDefined();
    await pick(en["change_request.screenshot"]);
    await waitFor(() => expect(record().disabled).toBe(false));
    fireEvent.click(record());
    await screen.findByText(/Asked by Asha/);
    expect(posted(seen, REQUESTS)).toEqual([
      {
        asked_by: "Asha",
        asked_via: "phone",
        asked_at: "2026-12-20T04:30:00Z",
        note: "",
        screenshot_asset_id: asset,
      },
    ]);
  });

  it("waits for the screenshot and does not leave out a failed one", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 500 }));
    const seen = show({});
    await fill();
    fireEvent.change(screen.getByLabelText("Call note"), { target: { value: "Rang up" } });
    await pick(en["change_request.screenshot"]);
    expect(record().disabled).toBe(true);
    expect(await screen.findByText(en["upload.error.failed"])).toBeDefined();
    fireEvent.click(record());
    expect(screen.getByText(en["photo.error.failed_pick"])).toBeDefined();
    expect(posted(seen, REQUESTS)).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: en["photo.discard"] }));
    expect(record().disabled).toBe(false);
    expect(screen.queryByText(en["photo.error.failed_pick"])).toBeNull();
    expect(document.activeElement).toBe(screen.getByLabelText(en["change_request.screenshot"]));
  });

  it("says when the screenshot is ready, and puts its refusal at it", async () => {
    show({
      [`POST ${REQUESTS}`]: problem(422, "validation", { screenshot_asset_id: "not_ready" }),
    });
    await fill();
    await pick(en["change_request.screenshot"]);
    expect(await screen.findByText(en["upload.ready"])).toBeDefined();
    fireEvent.click(record());
    const input = screen.getByLabelText(en["change_request.screenshot"]);
    await waitFor(() => expect(document.activeElement).toBe(input));
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.getElementById(input.getAttribute("aria-describedby") ?? "")?.textContent).toBe(
      en["photo.error.not_ready"],
    );
    expect(screen.queryByText(en["change_request.error.invalid"])).toBeNull();
  });
});
