import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { PhotosScreen } from "./PhotosScreen";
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
} from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

const OWNER = [...OWNER_CAPS, "photos.supplied.upload", "photos.approve", "photos.rights.confirm"];
const TEAM = [
  "restaurants.draft.edit",
  "restaurants.photos.upload",
  "restaurants.photos.rights_record",
];

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
  URL.createObjectURL = vi.fn(() => "blob:local");
  URL.revokeObjectURL = vi.fn();
  vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

type Photo = { id: string; state: string; comment: string | null };
const photoOf = (n: number): Photo => ({ id: id(n), state: "approved", comment: null });

// The menu where each dish shows the photo given for it.
function withPhotos(photos: Record<string, Photo> = {}, onboarding = "open") {
  const m = menu({ onboarding });
  for (const category of m.categories) {
    for (const i of category.items as { id: string; photo?: Photo | null }[]) {
      i.photo = photos[i.id] ?? null;
    }
  }
  return m;
}

const asset = (n: number) => id(1000 + n);
const valid = (a: string): Reply => ({
  body: { asset_id: a, state: "valid", rejection_reason: null, page_count: null },
});

// The upload routes: the n-th file asked for gets asset n.
function uploads(prefix: string): Routes {
  let asked = 0;
  const routes: Routes = {
    [`POST ${prefix}/photos/uploads`]: () => ({
      status: 201,
      body: { asset_id: asset(asked++), url: "https://files.example.test/", fields: { k: "v" } },
    }),
  };
  for (let n = 0; n < 70; n++) {
    routes[`POST ${prefix}/photos/uploads/${asset(n)}/complete`] = { status: 202 };
    routes[`GET ${prefix}/photos/uploads/${asset(n)}`] = valid(asset(n));
  }
  return routes;
}

function show(
  routes: Routes = {},
  props: {
    caps?: string[];
    api?: "restaurant" | "admin";
    menuBody?: unknown;
    readOnly?: boolean;
  } = {},
) {
  const api = props.api ?? "restaurant";
  const prefix = api === "admin" ? adminBase : base;
  const { client, seen } = scripted({
    "GET /api/auth/session":
      api === "admin" ? adminSession(props.caps ?? TEAM) : session(props.caps ?? OWNER),
    [`GET ${prefix}/menu`]: { body: props.menuBody ?? withPhotos() },
    ...uploads(prefix),
    ...routes,
  });
  renderAt(
    <AuthGate app={api === "admin" ? "admin" : "restaurant"} client={client}>
      <a href="/elsewhere">Elsewhere</a>
      <ReadOnlyContext.Provider value={props.readOnly ?? false}>
        <PhotosScreen api={api} rid={rid} />
      </ReadOnlyContext.Provider>
    </AuthGate>,
    "/",
    "en",
  );
  return seen;
}

const file = (name: string, type = "image/jpeg") => new File(["x"], name, { type });
const inputs = () => [...document.querySelectorAll<HTMLInputElement>('input[type="file"]')];
const many = () => inputs().find((i) => i.multiple) as HTMLInputElement;
const single = () => inputs().find((i) => !i.multiple) as HTMLInputElement;
async function add(...names: string[]) {
  await screen.findByRole("button", { name: en["photo.page.add"] });
  fireEvent.change(many(), { target: { files: names.map((n) => file(n)) } });
}
const save = () => screen.getByRole("button", { name: "Save" }) as HTMLButtonElement;
const dishOf = (name: string) =>
  screen.getByRole("combobox", { name: `Dish for ${name}` }) as HTMLSelectElement;
const choose = (name: string, iid: string) =>
  fireEvent.change(dishOf(name), { target: { value: iid } });
const tick = () => fireEvent.click(screen.getByRole("checkbox", { name: /we may use/ }));
const allReady = (n: number) => screen.findByText(`Files ready: ${n} of ${n}.`);
const row = (name: string) => screen.getByText(name).closest("li") as HTMLElement;
const posted = (seen: { method: string; path: string; body: unknown }[], path: string) =>
  seen.filter((r) => r.method === "POST" && r.path === path).map((r) => r.body);

describe("the Photos page", () => {
  it("a read-only restaurant gets no upload control and no refusal", async () => {
    const seen = show({}, { readOnly: true });
    await screen.findByRole("heading", { name: en["photo.page.title"] });
    await waitFor(() => expect(seen.some((s) => s.path === `${base}/menu`)).toBe(true));
    await waitFor(() => expect(screen.queryByText(en["common.loading"])).toBeNull());
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    expect(inputs()).toHaveLength(0);
  });

  it("uploads ten files at most three at a time", async () => {
    const release: (() => void)[] = [];
    let now = 0;
    let most = 0;
    vi.stubGlobal("fetch", async () => {
      most = Math.max(most, ++now);
      await new Promise<void>((resolve) => release.push(resolve));
      now--;
      return new Response(null, { status: 204 });
    });
    const seen = show();
    await add(...Array.from({ length: 10 }, (_, n) => `IMG_${n}.jpg`));
    await waitFor(() => expect(release).toHaveLength(3));
    expect(posted(seen, `${base}/photos/uploads`)).toHaveLength(3);
    for (let done = 0; done < 10; done++) {
      await waitFor(() => expect(release.length).toBeGreaterThan(done));
      release[done]?.();
    }
    await allReady(10);
    expect(most).toBe(3);
  });

  it("keeps the other files when one fails, and tries it again", async () => {
    let fail = true;
    vi.stubGlobal("fetch", async (_url: string, init: { body: FormData }) => {
      const broken = fail && (init.body.get("file") as File).name === "bad.jpg";
      return new Response(null, { status: broken ? 500 : 204 });
    });
    show();
    await add("good.jpg", "bad.jpg");
    const bad = await screen.findByText(en["upload.error.failed"]);
    expect(row("bad.jpg").contains(bad)).toBe(true);
    await waitFor(() =>
      expect(within(row("good.jpg")).getByText(en["upload.ready"])).toBeDefined(),
    );
    choose("good.jpg", item.dosa);
    choose("bad.jpg", item.coffee);
    tick();
    expect(save().disabled).toBe(true);
    expect(screen.getByText(en["photo.error.failed_pick"])).toBeDefined();
    fail = false;
    fireEvent.click(within(row("bad.jpg")).getByRole("button", { name: en["upload.try_again"] }));
    await allReady(2);
    await waitFor(() => expect(save().disabled).toBe(false));
    expect(dishOf("bad.jpg").value).toBe(item.coffee);
  });

  it("marks the same dish chosen twice and keeps Save off", async () => {
    show();
    await add("a.jpg", "b.jpg");
    await allReady(2);
    choose("a.jpg", item.dosa);
    choose("b.jpg", item.dosa);
    tick();
    expect(dishOf("a.jpg").getAttribute("aria-invalid")).toBeNull();
    expect(dishOf("b.jpg").getAttribute("aria-invalid")).toBe("true");
    expect(within(row("b.jpg")).getByText(en["photo.page.duplicate"])).toBeDefined();
    expect(save().disabled).toBe(true);
    const form = save().closest("form") as HTMLElement;
    expect(within(form).getByText(en["photo.page.need_own"])).toBeDefined();
    choose("b.jpg", item.coffee);
    expect(save().disabled).toBe(false);
  });

  it("keeps Save off until every file has a dish and the tick is set, and says why", async () => {
    show();
    await add("a.jpg", "b.jpg");
    await allReady(2);
    expect(screen.getByText(en["photo.page.need_dish"])).toBeDefined();
    expect(screen.getByText(en["photo.error.tick"])).toBeDefined();
    choose("a.jpg", item.dosa);
    choose("b.jpg", item.coffee);
    expect(screen.queryByText(en["photo.page.need_dish"])).toBeNull();
    expect(save().disabled).toBe(true);
    tick();
    expect(screen.queryByText(en["photo.error.tick"])).toBeNull();
    expect(save().disabled).toBe(false);
  });

  it("forgets the tick when a file is added, and keeps it when one is dropped", async () => {
    show();
    await add("a.jpg");
    await allReady(1);
    tick();
    await add("b.jpg");
    await allReady(2);
    const box = () => screen.getByRole("checkbox", { name: /we may use/ }) as HTMLInputElement;
    expect(box().checked).toBe(false);
    tick();
    fireEvent.click(within(row("a.jpg")).getByRole("button", { name: en["photo.discard"] }));
    expect(box().checked).toBe(true);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:local");
  });

  it("refuses more than 60 files with a message", async () => {
    const seen = show();
    await add(...Array.from({ length: 61 }, (_, n) => `IMG_${n}.jpg`));
    expect(screen.getByRole("alert").textContent).toBe(en["photo.page.too_many"]);
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(posted(seen, `${base}/photos/uploads`)).toEqual([]);
  });

  it("opens the picker from Change and Add with the dish chosen", async () => {
    const clicked = vi.spyOn(HTMLInputElement.prototype, "click");
    show({}, { menuBody: withPhotos({ [item.dosa]: photoOf(700) }) });
    const change = await screen.findByRole("button", { name: "Change photo of Masala Dosa" });
    const picture = screen.getByRole("img", { name: "Photo of Masala Dosa" });
    expect(picture.getAttribute("src")).toBe(`${base}/photo-versions/${id(700)}/image?w=320`);
    expect(picture.getAttribute("loading")).toBe("lazy");
    fireEvent.click(change);
    expect(clicked.mock.instances[0]).toBe(single());
    fireEvent.change(single(), { target: { files: [file("new.jpg")] } });
    expect(dishOf("new.jpg").value).toBe(item.dosa);
    await waitFor(() => expect(document.activeElement).toBe(dishOf("new.jpg")));
    fireEvent.click(screen.getByRole("button", { name: "Add photo of Filter Coffee" }));
    fireEvent.change(single(), { target: { files: [file("cup.jpg")] } });
    expect(dishOf("cup.jpg").value).toBe(item.coffee);
    await waitFor(() => expect(document.activeElement).toBe(dishOf("cup.jpg")));
  });

  it("on a live menu says that diners see the photos within a minute", async () => {
    show({
      [`GET ${base}/menu`]: {
        body: { ...withPhotos({}), onboarding: "ended", live_state: "live" },
      },
      [`POST ${base}/photos`]: { status: 204 },
    });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    expect(await screen.findByText(en["save.live"])).toBeDefined();
  });

  it("on a paused restaurant says that diners see the photos when the menu is back", async () => {
    show({
      [`GET ${base}/menu`]: {
        body: { ...withPhotos({}), onboarding: "ended", live_state: "paused" },
      },
      [`POST ${base}/photos`]: { status: 204 },
    });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    expect(await screen.findByText("Saved. Diners see it when the menu is back.")).toBeDefined();
  });

  it("saves every photo at once, shows the new pictures and empties New", async () => {
    let body = withPhotos({ [item.dosa]: photoOf(700) });
    const seen = show({
      [`GET ${base}/menu`]: () => ({ body }),
      [`POST ${base}/photos`]: () => {
        body = withPhotos({ [item.dosa]: photoOf(701), [item.coffee]: photoOf(702) });
        return { status: 204 };
      },
    });
    await add("a.jpg", "b.jpg");
    await allReady(2);
    choose("a.jpg", item.dosa);
    choose("b.jpg", item.coffee);
    tick();
    fireEvent.click(save());
    expect(await screen.findByText(en["save.not_live"])).toBeDefined();
    expect(posted(seen, `${base}/photos`)).toEqual([
      {
        confirmed: true,
        photos: [
          { item_id: item.dosa, replaces: id(700), asset_id: asset(0) },
          { item_id: item.coffee, replaces: null, asset_id: asset(1) },
        ],
      },
    ]);
    await waitFor(() =>
      expect(screen.getByRole("img", { name: "Photo of Filter Coffee" }).getAttribute("src")).toBe(
        `${base}/photo-versions/${id(702)}/image?w=320`,
      ),
    );
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  it("names the dish someone else changed, keeps the files and shows theirs", async () => {
    let body = withPhotos({ [item.dosa]: photoOf(700) });
    const seen = show({
      [`GET ${base}/menu`]: () => ({ body }),
      [`POST ${base}/photos`]: (s) => {
        const sent = s.body as { photos: { replaces: string | null }[] };
        if (sent.photos[1]?.replaces === id(701)) return { status: 204 };
        body = withPhotos({ [item.dosa]: photoOf(701) });
        return problem(409, "photo_changed", { "photos[1].replaces": "changed" });
      },
    });
    await add("a.jpg", "b.jpg");
    await allReady(2);
    choose("a.jpg", item.coffee);
    choose("b.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    const message = await screen.findByText(/Someone else changed the photo of Masala Dosa/);
    expect(message).toBeDefined();
    const theirs = within(within(row("b.jpg")).getByRole("figure")).getByRole("img");
    expect(theirs.getAttribute("src")).toContain(id(701));
    expect(within(row("b.jpg")).getByText(en["photo.theirs"])).toBeDefined();
    expect(dishOf("a.jpg").value).toBe(item.coffee);
    await waitFor(() => expect(document.activeElement).toBe(dishOf("b.jpg")));
    await waitFor(() => expect(save().disabled).toBe(false));
    fireEvent.click(save());
    expect(await screen.findByText(en["save.not_live"])).toBeDefined();
    expect(posted(seen, `${base}/photos`)[1]).toMatchObject({
      photos: [{ asset_id: asset(0) }, { asset_id: asset(1), replaces: id(701) }],
    });
  });

  it("drops the conflict message with the file or the dish it spoke of", async () => {
    show({
      [`POST ${base}/photos`]: problem(409, "photo_changed", { "photos[0].replaces": "changed" }),
    });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    await screen.findByText(/Someone else changed/);
    expect(within(row("a.jpg")).getByText(en["photo.page.removed_theirs"])).toBeDefined();
    choose("a.jpg", item.coffee);
    expect(screen.queryByText(/Someone else/)).toBeNull();
  });

  it("marks a dish archived meanwhile at its file", async () => {
    let body = withPhotos();
    show({
      [`GET ${base}/menu`]: () => ({ body }),
      [`POST ${base}/photos`]: () => {
        body = withPhotos();
        const breakfast = body.categories[0];
        if (breakfast) breakfast.items = breakfast.items.filter((i) => i.id !== item.dosa);
        return problem(422, "validation", { "photos[1].item_id": "item_unknown" });
      },
    });
    await add("a.jpg", "b.jpg");
    await allReady(2);
    choose("a.jpg", item.coffee);
    choose("b.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    const message = await screen.findByText(en["photo.page.item_unknown"]);
    expect(row("b.jpg").contains(message)).toBe(true);
    expect(dishOf("b.jpg").getAttribute("aria-invalid")).toBe("true");
    await waitFor(() => expect(dishOf("b.jpg").value).toBe(""));
    await waitFor(() => expect(document.activeElement).toBe(dishOf("b.jpg")));
    expect(save().disabled).toBe(true);
  });

  it("marks a file that is not ready, and a dish that takes no AI image", async () => {
    let answer = problem(422, "validation", { "photos[0].asset_id": "not_ready" });
    show({ [`POST ${base}/photos`]: () => answer });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    answer = problem(409, "photo_original_exists", {
      "photos[0].item_id": "photo_original_exists",
    });
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.original_exists"])).toBeDefined();
    answer = problem(422, "validation", { "photos[0].asset_id": "not_ready" });
    await waitFor(() => expect(save().disabled).toBe(false));
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.error.not_ready"])).toBeDefined();
    await waitFor(() => expect(document.activeElement).toBe(dishOf("a.jpg")));
    expect(save().disabled).toBe(true);
    expect(screen.getByRole("button", { name: en["upload.try_again"] })).toBeDefined();
  });

  it("keeps the files when the Save fails for another reason", async () => {
    show({ [`POST ${base}/photos`]: problem(500, "internal") });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    expect(await screen.findByText(en["auth.error.generic"])).toBeDefined();
    expect(dishOf("a.jpg").value).toBe(item.dosa);
  });

  it("locks the page for the team while an approval waits", async () => {
    show({}, { api: "admin", menuBody: withPhotos({}, "waiting") });
    expect(await screen.findByText(en["change_request.waiting"])).toBeDefined();
    const button = screen.getByRole("button", { name: en["photo.page.add"] });
    expect(button.matches(":disabled")).toBe(true);
    expect(
      screen.getByRole("button", { name: "Add photo of Filter Coffee" }).matches(":disabled"),
    ).toBe(true);
  });

  it("asks the team for the source and the checklist", async () => {
    const seen = show({ [`POST ${adminBase}/photos`]: { status: 204 } }, { api: "admin" });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    expect(screen.getByText(en["photo.error.source"])).toBeDefined();
    fireEvent.click(screen.getByRole("radio", { name: en["photo.source.ai_generated"] }));
    expect(screen.getByText(en["photo.error.checklist"])).toBeDefined();
    for (const point of [
      "matches_description",
      "no_absent_ingredients",
      "resembles_actual_dish",
    ] as const) {
      fireEvent.click(screen.getByRole("checkbox", { name: en[`photo.check.${point}`] }));
    }
    fireEvent.click(save());
    expect(await screen.findByText(en["photo.saved"])).toBeDefined();
    expect(posted(seen, `${adminBase}/photos`)[0]).toMatchObject({
      source: "ai_generated",
      checklist: {
        matches_description: true,
        no_absent_ingredients: true,
        resembles_actual_dish: true,
      },
    });
  });

  it("says that the menu has no dishes", async () => {
    show({}, { menuBody: menu({ categories: [] }) });
    expect(await screen.findByText(en["photo.page.no_dishes"])).toBeDefined();
    expect(screen.queryByRole("button", { name: en["photo.page.add"] })).toBeNull();
  });

  it("has nothing for someone without the photo rights", async () => {
    show({}, { caps: OWNER_CAPS });
    expect(await screen.findByText(en["item.error.forbidden"])).toBeDefined();
    expect(screen.queryByRole("button", { name: en["photo.page.add"] })).toBeNull();
  });

  it("asks before the page is left with unsaved files", async () => {
    const ask = vi.spyOn(window, "confirm").mockReturnValue(false);
    show();
    await screen.findByRole("button", { name: en["photo.page.add"] });
    const leave = () => fireEvent.click(screen.getByRole("link", { name: "Elsewhere" }));
    const unload = () => {
      const event = new Event("beforeunload", { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(unload()).toBe(false);
    await add("a.jpg");
    expect(unload()).toBe(true);
    expect(leave()).toBe(false);
    expect(ask).toHaveBeenCalledWith(en["photo.page.leave"]);
  });

  it("makes small previews one at a time and lets each bitmap go", async () => {
    let now = 0;
    let most = 0;
    const close = vi.fn();
    const bitmaps = vi.fn(async () => {
      most = Math.max(most, ++now);
      await new Promise((resolve) => setTimeout(resolve, 5));
      now--;
      return { width: 320, height: 240, close };
    });
    vi.stubGlobal("createImageBitmap", bitmaps);
    const drawImage = vi.fn();
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({ drawImage } as never);
    show();
    await add("a.jpg", "b.jpg", "c.jpg");
    await waitFor(() => expect(close).toHaveBeenCalledTimes(3));
    expect(most).toBe(1);
    expect(bitmaps.mock.calls[0]).toEqual([expect.any(File), { resizeWidth: 320 }]);
    expect(drawImage).toHaveBeenCalledTimes(3);
    expect(URL.createObjectURL).not.toHaveBeenCalled();
    expect(within(row("a.jpg")).getByRole("img", { name: "Photo of a.jpg" })).toBeDefined();
  });

  it("draws no preview wider than 320 pixels, also where resizeWidth is ignored", async () => {
    const bitmap = { width: 4000, height: 3000, close: vi.fn() };
    vi.stubGlobal("createImageBitmap", async () => bitmap);
    const drawImage = vi.fn();
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({ drawImage } as never);
    show();
    await add("a.jpg");
    await waitFor(() => expect(bitmap.close).toHaveBeenCalled());
    const canvas = within(row("a.jpg")).getByRole("img") as HTMLCanvasElement;
    expect([canvas.width, canvas.height]).toEqual([320, 240]);
    expect(drawImage).toHaveBeenCalledWith(bitmap, 0, 0, 320, 240);
  });

  it("takes no more files while a Save is in flight", async () => {
    show({ [`POST ${base}/photos`]: { body: {} } });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    const buttons = () => [
      screen.getByRole("button", { name: en["photo.page.add"] }) as HTMLButtonElement,
      ...(screen.getAllByRole("button", {
        name: /^(Add|Change) photo of /,
      }) as HTMLButtonElement[]),
    ];
    expect(buttons().length).toBeGreaterThan(1);
    expect(buttons().every((b) => !b.disabled)).toBe(true);
    fireEvent.click(save());
    expect(buttons().every((b) => b.disabled)).toBe(true);
    await screen.findByText(en["save.not_live"]);
    expect(buttons().every((b) => !b.disabled)).toBe(true);
  });

  it("moves the focus to Add photos after a Save", async () => {
    show({ [`POST ${base}/photos`]: { body: {} } });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    save().focus();
    fireEvent.click(save());
    await screen.findByText(en["save.not_live"]);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: en["photo.page.add"] }),
      ),
    );
  });

  it("shows the file itself when no small preview can be made", async () => {
    vi.stubGlobal("createImageBitmap", async () => {
      throw new Error("no");
    });
    show();
    await add("a.jpg");
    await waitFor(() =>
      expect(within(row("a.jpg")).getByRole("img").getAttribute("src")).toBe("blob:local"),
    );
  });

  it("does not overwrite a photo that another person saved after the dish was chosen", async () => {
    let body = withPhotos({ [item.dosa]: photoOf(700) });
    const seen = show({
      [`GET ${base}/menu`]: () => ({ body }),
      [`POST ${base}/photos`]: () => {
        // Refused for the other file; the menu read after it has their new photo.
        body = withPhotos({ [item.dosa]: photoOf(701) });
        return problem(422, "validation", { "photos[1].asset_id": "not_ready" });
      },
    });
    await add("a.jpg", "b.jpg");
    await allReady(2);
    choose("a.jpg", item.dosa);
    choose("b.jpg", item.coffee);
    tick();
    fireEvent.click(save());
    await screen.findByText(en["photo.error.not_ready"]);
    await waitFor(() =>
      expect(
        within(screen.getByRole("region", { name: "Breakfast" }))
          .getByRole("img", { name: "Photo of Masala Dosa" })
          .getAttribute("src"),
      ).toBe(`${base}/photo-versions/${id(701)}/image?w=320`),
    );
    fireEvent.click(within(row("b.jpg")).getByRole("button", { name: en["photo.discard"] }));
    await waitFor(() => expect(save().disabled).toBe(false));
    fireEvent.click(save());
    await waitFor(() => expect(posted(seen, `${base}/photos`)).toHaveLength(2));
    expect(posted(seen, `${base}/photos`)[1]).toMatchObject({
      photos: [{ item_id: item.dosa, replaces: id(700) }],
    });
  });

  it("locks the New list while a Save is on its way", async () => {
    show({ [`POST ${base}/photos`]: problem(500, "internal") });
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    tick();
    fireEvent.click(save());
    expect(dishOf("a.jpg").matches(":disabled")).toBe(true);
    expect(screen.getByRole("checkbox", { name: /we may use/ }).matches(":disabled")).toBe(true);
    await screen.findByText(en["auth.error.generic"]);
    expect(dishOf("a.jpg").matches(":disabled")).toBe(false);
  });

  it("drops a waiting file and a running one, and aborts what is being sent", async () => {
    const sent: { name: string; signal: AbortSignal; done: () => void }[] = [];
    vi.stubGlobal("fetch", (_url: string, init: { body: FormData; signal: AbortSignal }) => {
      return new Promise<Response>((resolve) => {
        sent.push({
          name: (init.body.get("file") as File).name,
          signal: init.signal,
          done: () => resolve(new Response(null, { status: 204 })),
        });
      });
    });
    show();
    await add("1.jpg", "2.jpg", "3.jpg", "4.jpg", "5.jpg");
    await waitFor(() => expect(sent).toHaveLength(3));
    const drop = (name: string) =>
      fireEvent.click(within(row(name)).getByRole("button", { name: en["photo.discard"] }));
    drop("4.jpg");
    drop("1.jpg");
    expect(sent.find((s) => s.name === "1.jpg")?.signal.aborted).toBe(true);
    // The slot is free although the dropped request never answers.
    await waitFor(() => expect(sent).toHaveLength(4));
    expect(sent[3]?.name).toBe("5.jpg");
  });

  it("stops everything when the page is left with files waiting", async () => {
    const signals: AbortSignal[] = [];
    vi.stubGlobal("fetch", (_url: string, init: { signal: AbortSignal }) => {
      signals.push(init.signal);
      return new Promise<Response>(() => {});
    });
    const seen = show();
    await add("1.jpg", "2.jpg", "3.jpg", "4.jpg", "5.jpg");
    await waitFor(() => expect(signals).toHaveLength(3));
    cleanup();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(signals.every((s) => s.aborted)).toBe(true);
    expect(posted(seen, `${base}/photos/uploads`)).toHaveLength(3);
  });

  it("forgets that there were too many files once some are dropped", async () => {
    show();
    await add("a.jpg");
    await add(...Array.from({ length: 60 }, (_, n) => `IMG_${n}.jpg`));
    expect(screen.getByText(en["photo.page.too_many"])).toBeDefined();
    fireEvent.click(within(row("a.jpg")).getByRole("button", { name: en["photo.discard"] }));
    expect(screen.queryByText(en["photo.page.too_many"])).toBeNull();
  });

  it("lets the original-photo mark go when the team takes the restaurant's photos", async () => {
    show(
      {
        [`POST ${adminBase}/photos`]: problem(409, "photo_original_exists", {
          "photos[0].item_id": "photo_original_exists",
        }),
      },
      { api: "admin" },
    );
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    fireEvent.click(screen.getByRole("radio", { name: en["photo.source.ai_generated"] }));
    for (const box of screen.getAllByRole("checkbox")) fireEvent.click(box);
    fireEvent.click(save());
    await screen.findByText(en["photo.error.original_exists"]);
    fireEvent.click(screen.getByRole("radio", { name: en["photo.source.restaurant_original"] }));
    expect(screen.queryByText(en["photo.error.original_exists"])).toBeNull();
  });

  it("after onboarding locks the team until a request is recorded, and names it", async () => {
    const record = {
      id: id(500),
      asked_by: "Owner",
      asked_via: "phone",
      asked_at: "2026-12-20T04:30:00Z",
      note: "Photos",
      expires_at: "2099-01-01T00:00:00Z",
    };
    const seen = show(
      {
        [`GET ${adminBase}/change-requests/current`]: { body: { change_requests: [] } },
        [`POST ${adminBase}/change-requests`]: { status: 201, body: record },
        [`POST ${adminBase}/photos`]: { status: 204 },
      },
      { api: "admin", menuBody: withPhotos({}, "ended") },
    );
    await screen.findByText(en["change_request.locked"]);
    const addButton = screen.getByRole("button", { name: en["photo.page.add"] });
    expect(addButton.matches(":disabled")).toBe(true);
    fireEvent.change(screen.getByLabelText(en["change_request.asked_by"]), {
      target: { value: "Owner" },
    });
    fireEvent.change(screen.getByLabelText(en["change_request.when"]), {
      target: { value: "2026-12-20T10:00" },
    });
    fireEvent.change(screen.getByLabelText(en["change_request.note"]), {
      target: { value: "Photos" },
    });
    fireEvent.click(screen.getByRole("button", { name: en["change_request.record"] }));
    await waitFor(() => expect(addButton.matches(":disabled")).toBe(false));
    await add("a.jpg");
    await allReady(1);
    choose("a.jpg", item.dosa);
    fireEvent.click(screen.getByRole("radio", { name: en["photo.source.restaurant_original"] }));
    for (const box of screen.getAllByRole("checkbox")) {
      if (box !== screen.getByRole("checkbox", { name: en["photo.rights_one"] })) {
        fireEvent.click(box);
      }
    }
    expect(save().disabled).toBe(true);
    fireEvent.click(screen.getByRole("checkbox", { name: en["photo.rights_one"] }));
    fireEvent.click(save());
    await screen.findByText(en["photo.saved"]);
    const post = seen.find((r) => r.method === "POST" && r.path === `${adminBase}/photos`);
    expect(post?.changeRequest).toBe(id(500));
    expect(post?.body).toMatchObject({ source: "restaurant_original", confirmed: true });
  });
});
