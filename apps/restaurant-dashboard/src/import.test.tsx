import {
  act,
  cleanup,
  configure,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { membership, restA, sessionOf } from "@menuly/dashboard-shell/testing";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { routes } from "./routes";

// The upload of the printed menu by an Owner or Manager (D-202).

// The menu is drawn when the test says so.
let draw: (() => void) | undefined;
vi.mock("@menuly/branding", async (original) => ({
  ...(await original()),
  ShownMenu: ({ menu, onDrawn }: { menu: { name: { en: string } }; onDrawn?: () => void }) => {
    draw = onDrawn;
    return <p>Drawn: {menu.name.en}</p>;
  },
}));
configure({ asyncUtilTimeout: 4000 });
beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.history.replaceState(null, "", "/");
});

const CAPS = [
  "dashboard.view",
  "content.draft.edit",
  "content.approve",
  "menu.import",
  "translation.languages.select",
  "translation.approve",
];
const REST = `/api/restaurants/${restA}`;
const IMPORTS = `${REST}/menu-imports`;
const FILES = `${REST}/menu-import-files`;
const MID = "00000000-0000-0000-0000-0000000000f1";
const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
const UPLOAD_PATH = `/r/${restA}/import`;
const CHECK_PATH = `${UPLOAD_PATH}/${MID}`;

const restaurant = (over: object = {}) => ({
  body: {
    id: restA,
    display_name: "Cafe A",
    slug: "cafe-a",
    status: "active",
    dashboard_access: "full",
    public_url: "https://cafe-a.menuly.localhost",
    ...over,
  },
});

const picked = {
  body: {
    languages: ["kn", "hi", "ta"].map((locale) => ({
      locale,
      enabled: locale === "kn",
      total: 0,
      approved: 0,
      outdated: 0,
      waiting: 0,
      missing: 0,
    })),
  },
};

const row = (n: number, kind: "category" | "item", name: string, review: string) => ({
  id: id(n),
  kind,
  parent_row_id: kind === "item" ? id(1) : null,
  page: 1,
  flags: [],
  price_mode: kind === "item" ? "listed" : null,
  prices: kind === "item" ? [{ amount_paise: 4000 }] : [],
  price_printed: kind === "item" ? "40" : null,
  price_doubtful: false,
  box: [0.1, 0.2, 0.5, 0.3],
  price_box: null,
  double_of: null,
  review_state: review,
  version: 2,
  texts: [
    {
      field: "name",
      position: 0,
      locale: "en",
      text: name,
      origin: "printed",
      confidence: 1,
      box: [0.1, 0.2, 0.5, 0.3],
      state: "pending",
      doubtful: false,
    },
  ],
});

const detail = {
  body: {
    id: MID,
    state: "ready",
    locales: ["en", "kn"],
    created_at: "2026-12-23T05:00:00Z",
    translating: false,
    translation_error: null,
    pages: [
      {
        seq: 1,
        asset_id: id(900),
        page_no: 1,
        state: "done",
        error: null,
        url: "https://files.example.test/page-1.jpg",
        width: 100,
        height: 200,
      },
    ],
    rows: [
      row(1, "category", "Dosa", "accepted"),
      row(2, "item", "Idli", "accepted"),
      row(3, "item", "Vada", "pending"),
    ],
  },
};

function mount(path: string, extra: Record<string, Reply> = {}, caps = CAPS, over: object = {}) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({
      kind: "restaurant",
      memberships: [membership(restA, "Cafe A", caps)],
    }),
    [`GET ${REST}`]: restaurant(over),
    [`GET ${IMPORTS}`]: { body: { imports: [] } },
    [`GET ${REST}/languages`]: picked,
    [`GET ${IMPORTS}/${MID}`]: detail,
    [`GET ${IMPORTS}/${MID}/translation-estimate`]: {
      body: { characters: { kn: 40 }, waiting_for_english: 0 },
    },
    ...extra,
  });
  renderAt(<DashboardApp app="restaurant" routes={routes} client={client} />, path);
  return seen;
}

const uploading: Record<string, Reply> = {
  [`POST ${FILES}`]: {
    status: 201,
    body: { asset_id: id(900), url: "https://files.example.test/", fields: { key: "k" } },
  },
  [`POST ${FILES}/${id(900)}/complete`]: { status: 202 },
  [`GET ${FILES}/${id(900)}`]: {
    body: { asset_id: id(900), state: "valid", rejection_reason: null, page_count: 2 },
  },
  [`GET ${IMPORTS}/estimate`]: {
    body: { pages: 2, characters_from: 600, characters_to: 3000, pages_left: 28 },
  },
  [`POST ${IMPORTS}`]: { status: 201, body: { id: MID } },
};

const chooseFile = async () =>
  fireEvent.change(await screen.findByLabelText("Photos or a PDF of the menu"), {
    target: { files: [new File(["x"], "menu.jpg", { type: "image/jpeg" })] },
  });

describe("upload page", () => {
  it("uploads and starts reading through the restaurant's own paths", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
    const seen = mount(UPLOAD_PATH, uploading);
    expect(await screen.findByRole("heading", { name: en["menuImport.own.title"] })).toBeDefined();
    await chooseFile();
    const start = await screen.findByRole("button", { name: "Start reading" });
    await waitFor(() => expect((start as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(start);
    expect(await screen.findByRole("heading", { name: "Check what was read" })).toBeDefined();
    const sent = seen.find((r) => r.method === "POST" && r.path === FILES);
    expect(sent?.body).toMatchObject({ purpose: "menu_source_own" });
    expect(seen.filter((r) => r.path.startsWith("/api/admin"))).toEqual([]);
  });

  it("says when the restaurant has uploaded too many files", async () => {
    mount(UPLOAD_PATH, { [`POST ${FILES}`]: problem(429, "menu_file_limit") });
    await chooseFile();
    expect(await screen.findByText(en["upload.error.menu_file_limit"])).toBeDefined();
  });
});

describe("check page", () => {
  it("opens at the first row not checked", async () => {
    mount(CHECK_PATH);
    const vada = await screen.findByRole("button", { name: /^Vada/ });
    expect(vada.getAttribute("aria-expanded")).toBe("true");
    const name = screen.getByLabelText("Name in English") as HTMLInputElement;
    expect(name.value).toBe("Vada");
    // No keyboard covers the page picture before the person taps a field.
    expect(document.activeElement).not.toBe(name);
  });

  it("keeps the row open that the person types in", async () => {
    let reads = 0;
    const read = (first: string, translating: boolean) => ({
      body: {
        ...detail.body,
        translating,
        rows: [
          row(1, "category", "Dosa", "accepted"),
          row(2, "item", "Idli", first),
          row(3, "item", "Vada", "pending"),
        ],
      },
    });
    mount(CHECK_PATH, {
      // A new draft reopens an earlier row while the person types.
      [`GET ${IMPORTS}/${MID}`]: () =>
        reads++ === 0 ? read("accepted", true) : read("pending", false),
    } as Record<string, Reply>);
    fireEvent.change(await screen.findByLabelText("Name in English"), {
      target: { value: "Medu Vada" },
    });
    await waitFor(() =>
      expect(screen.getByRole("button", { name: /^Idli/ }).textContent).toContain(
        en["menuImport.status.pending"],
      ),
    );
    expect((screen.getByLabelText("Name in English") as HTMLInputElement).value).toBe("Medu Vada");
  });

  it("says when the translation limit is reached", async () => {
    mount(CHECK_PATH, {
      [`POST ${IMPORTS}/${MID}/translate`]: problem(409, "daily_translation_limit"),
    });
    fireEvent.click(await screen.findByRole("button", { name: /^Translate/ }));
    expect(await screen.findByText(en["menuImport.failure.daily_translation_limit"])).toBeDefined();
  });

  it("offers no change to a read-only restaurant", async () => {
    mount(CHECK_PATH, {}, CAPS, { dashboard_access: "read_only" });
    await screen.findByRole("button", { name: /^Vada/ });
    for (const name of [/^Accept$/, /^Reject$/, /^Add a missed/, /^Discard/, /^Translate/]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    expect(screen.queryByLabelText("Name in English")).toBeNull();
  });

  it("offers no upload to a read-only restaurant", async () => {
    mount(UPLOAD_PATH, {}, CAPS, { dashboard_access: "read_only" });
    await screen.findByRole("heading", { name: en["menuImport.own.title"] });
    expect(screen.queryByLabelText("Photos or a PDF of the menu")).toBeNull();
    expect(screen.queryByRole("button", { name: "Start reading" })).toBeNull();
  });
});

describe("ways in", () => {
  const menu = {
    body: {
      settings: {
        tax_display: "not_specified",
        unavailable_default: "show",
        search_indexable: true,
        version: 1,
      },
      categories: [],
      onboarding: "ended",
    },
  };
  const pages = {
    [`GET ${REST}/menu`]: menu,
    [`GET ${REST}/publications/current`]: problem(404, "not_found"),
    [`GET ${REST}/review-requests`]: { body: { review_requests: [] } },
  };

  for (const [what, path] of [
    ["the start page", `/r/${restA}`],
    ["the empty menu page", `/r/${restA}/menu`],
  ] as const) {
    it(`links to the upload from ${what}`, async () => {
      mount(path, pages);
      const link = await screen.findByRole("link", { name: en["menuImport.own.link"] });
      expect(link.getAttribute("href")).toBe(UPLOAD_PATH);
    });

    it(`has no link on ${what} without menu.import`, async () => {
      mount(
        path,
        pages,
        CAPS.filter((c) => c !== "menu.import"),
      );
      await screen.findByRole("heading", { level: 1 });
      await waitFor(() => expect(screen.queryByText(en["common.loading"])).toBeNull());
      expect(screen.queryByRole("link", { name: en["menuImport.own.link"] })).toBeNull();
    });
  }
});

const PREVIEW = `${IMPORTS}/${MID}/preview`;
const APPLY = `${IMPORTS}/${MID}/apply`;
const PUBLISH_PATH = `${CHECK_PATH}/publish`;

const shown = (name = "Cafe A") => ({
  template: "ember",
  main_colour: "",
  accent_colour: "",
  effects: false,
  logo: null,
  cover: null,
  google_rating: "",
  google_reviews: 0,
  name: { en: name },
  slogan: null,
  description: null,
  languages: ["en"],
  locality: "",
  city: "",
  tax_display: "inclusive",
  categories: [],
  words: {},
});

const preview = (over: object = {}) => ({
  body: {
    live: true,
    seen_sha256: "a".repeat(64),
    menu: shown(),
    not_added: [],
    translations_not_added: 0,
    ...over,
  },
});

const accepted = (extra: object = {}) => ({
  body: {
    ...detail.body,
    rows: [
      row(1, "category", "Dosa", "accepted"),
      row(2, "item", "Idli", "accepted"),
      { ...row(3, "item", "Vada", "accepted"), ...extra },
    ],
  },
});

const details = {
  dietary: {
    dietary_class: "veg",
    jain_friendly: true,
    vegan: false,
    allergen_state: "contains",
    allergen_codes: ["milk"],
  },
};

const menuRead = (onboarding: string) => ({
  body: {
    settings: {
      tax_display: "inclusive",
      unavailable_default: "show",
      search_indexable: true,
      version: 1,
    },
    categories: [],
    onboarding,
  },
});

const done = {
  body: {
    state: "applied",
    sections: 1,
    dishes: 2,
    translations: 3,
    translations_not_added: 0,
    not_added: [],
  },
};

const standing = {
  body: {
    state: "live",
    published_at: "2026-12-29T04:30:00Z",
    behind: false,
    approval_waiting: false,
    left_out: [],
    left_out_photos: 0,
    left_out_branding: false,
  },
};

function publishPage(extra: Record<string, Reply> = {}) {
  return mount(PUBLISH_PATH, {
    [`GET ${IMPORTS}/${MID}`]: accepted(),
    [`GET ${PREVIEW}`]: preview(),
    [`GET ${REST}/menu`]: menuRead("ended"),
    [`GET ${REST}/publications/current`]: standing,
    [`POST ${APPLY}`]: done,
    ...extra,
  });
}

const button = (name: string) =>
  screen.findByRole("button", { name }) as Promise<HTMLButtonElement>;
const drawn = async () => {
  await screen.findByText("Drawn: Cafe A");
  act(() => draw?.());
};

describe("diet details", () => {
  it("are typed on a dish and saved with it", async () => {
    const seen = mount(CHECK_PATH, {
      [`PATCH ${IMPORTS}/${MID}/rows/${id(3)}`]: { body: row(3, "item", "Vada", "accepted") },
    });
    fireEvent.change(await screen.findByLabelText(en["item.dietary"]), {
      target: { value: "veg" },
    });
    fireEvent.click(screen.getByRole("checkbox", { name: en["item.jain"] }));
    fireEvent.click(screen.getByRole("radio", { name: en["allergen.state.contains"] }));
    fireEvent.click(screen.getByRole("checkbox", { name: en["allergen.milk"] }));
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    await waitFor(() => expect(seen.some((r) => r.method === "PATCH")).toBe(true));
    expect(seen.find((r) => r.method === "PATCH")?.body).toMatchObject(details);
  });

  it("are not sent for a dish where none were typed", async () => {
    const seen = mount(CHECK_PATH, {
      [`PATCH ${IMPORTS}/${MID}/rows/${id(3)}`]: { body: row(3, "item", "Vada", "accepted") },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Accept" }));
    await waitFor(() => expect(seen.some((r) => r.method === "PATCH")).toBe(true));
    expect(seen.find((r) => r.method === "PATCH")?.body).not.toHaveProperty("dietary");
  });
});

describe("publish page", () => {
  it("is reached from the check page once dishes are accepted", async () => {
    mount(CHECK_PATH, { [`GET ${IMPORTS}/${MID}`]: accepted() });
    const link = await screen.findByRole("link", { name: en["menuImport.publish.see"] });
    expect(link.getAttribute("href")).toBe(PUBLISH_PATH);
  });

  it("publishes only the menu that is drawn", async () => {
    const seen = publishPage();
    const publish = await button("Publish");
    expect(publish.disabled).toBe(true);
    await drawn();
    expect(screen.queryByRole("checkbox", { name: en["dietary.tick"] })).toBeNull();
    await waitFor(() => expect(publish.disabled).toBe(false));
    fireEvent.click(publish);
    expect(await screen.findByText(/Dishes: 2/)).toBeDefined();
    expect(seen.find((r) => r.path === APPLY)?.body).toEqual({
      seen_sha256: "a".repeat(64),
      dietary_confirmed: false,
    });
  });

  it("waits for the tick on the diet details, which it lists", async () => {
    const seen = publishPage({ [`GET ${IMPORTS}/${MID}`]: accepted(details) });
    const tick = await screen.findByRole("checkbox", { name: en["dietary.tick"] });
    const section = screen.getByRole("region", { name: en["menuImport.publish.details"] });
    expect(within(section).getByText("Vada")).toBeDefined();
    expect(section.textContent).toContain("Vegetarian");
    expect(section.textContent).toContain("Milk");
    await drawn();
    const publish = await button("Publish");
    expect(publish.disabled).toBe(true);
    fireEvent.click(tick);
    fireEvent.click(publish);
    await waitFor(() => expect(seen.some((r) => r.path === APPLY)).toBe(true));
    expect(seen.find((r) => r.path === APPLY)?.body).toMatchObject({ dietary_confirmed: true });
  });

  it("shows what stays out and the doubles that were accepted", async () => {
    publishPage({
      [`GET ${IMPORTS}/${MID}`]: accepted({
        flags: ["possible_double"],
        double_of: { name: "Idli", row_id: id(2) },
      }),
      [`GET ${PREVIEW}`]: preview({
        not_added: [{ row_id: id(2), reason: "english_name_missing" }],
        translations_not_added: 2,
      }),
    });
    expect(await screen.findByText("Idli: no English name")).toBeDefined();
    expect(screen.getByText(/Translations left out/)).toBeDefined();
    expect(screen.getByText("Vada: May repeat this dish: Idli")).toBeDefined();
  });

  it("shows the menu again when it changed since it was looked at", async () => {
    let reads = 0;
    mount(PUBLISH_PATH, {
      [`GET ${IMPORTS}/${MID}`]: accepted(),
      [`GET ${REST}/menu`]: menuRead("ended"),
      [`POST ${APPLY}`]: problem(409, "content_changed"),
      [`GET ${PREVIEW}`]: () => preview({ menu: shown(reads++ === 0 ? "Cafe A" : "Cafe B") }),
    } as Record<string, Reply>);
    await drawn();
    fireEvent.click(await button("Publish"));
    expect(await screen.findByText("Drawn: Cafe B")).toBeDefined();
    expect(screen.getByRole("alert").textContent).toBe(en["menu_approval.changed"]);
    expect((await button("Publish")).disabled).toBe(true);
  });

  it("lists the details of the menu the token is for", async () => {
    // Another phone corrects the allergens while the page loads.
    let corrected = false;
    publishPage({
      [`GET ${PREVIEW}`]: async () => {
        await new Promise((resolve) => setTimeout(resolve, 20));
        corrected = true;
        return preview();
      },
      [`GET ${IMPORTS}/${MID}`]: () =>
        accepted({
          dietary: { ...details.dietary, allergen_codes: [corrected ? "peanuts" : "milk"] },
        }),
    } as unknown as Record<string, Reply>);
    const section = await screen.findByRole("region", { name: en["menuImport.publish.details"] });
    expect(section.textContent).toContain(en["allergen.peanuts"]);
  });

  it("says that the upload was added when the first answer was lost", async () => {
    let sent = 0;
    const closed = () => sent > 0;
    publishPage({
      [`GET ${IMPORTS}/${MID}`]: () => ({
        body: { ...accepted().body, state: closed() ? "applied" : "ready" },
      }),
      [`GET ${PREVIEW}`]: () => (closed() ? problem(409, "import_closed") : preview()),
      [`POST ${APPLY}`]: () => {
        if (sent++ === 0) throw new Error("connection lost");
        return problem(409, "import_closed");
      },
    } as unknown as Record<string, Reply>);
    await drawn();
    fireEvent.click(await button("Publish"));
    await screen.findByText(en["auth.error.generic"]);
    fireEvent.click(await button("Publish"));
    expect(await screen.findByText(en["menuImport.state.applied"])).toBeDefined();
    expect(screen.queryByText(en["menuImport.closed"])).toBeNull();
    expect(screen.queryByRole("button", { name: "Publish" })).toBeNull();
    const link = screen.getByRole("link", { name: en["menuImport.add.see_menu"] });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/menu`);
  });

  it("names the dishes that go into a hidden section", async () => {
    const menu = menuRead("ended");
    const section = (visibility: string) => ({
      body: {
        ...menu.body,
        categories: [
          { id: id(50), name: "DOSA", sort_order: 1, visibility, version: 1, items: [] },
        ],
      },
    });
    publishPage({ [`GET ${REST}/menu`]: section("hidden") });
    const list = await screen.findByRole("region", { name: en["menuImport.publish.hidden"] });
    expect(list.textContent).toContain("Idli");
    expect(list.textContent).toContain("Vada");
    cleanup();
    publishPage({ [`GET ${REST}/menu`]: section("visible") });
    await screen.findByText("Drawn: Cafe A");
    expect(screen.queryByText(en["menuImport.publish.hidden"])).toBeNull();
  });

  it("adds to a menu that is not live, then sends to Publish", async () => {
    publishPage({
      [`GET ${PREVIEW}`]: preview({ live: false }),
      [`GET ${REST}/menu`]: menuRead("open"),
    });
    await drawn();
    fireEvent.click(await button("Add to the menu"));
    const link = await screen.findByRole("link", { name: en["menuImport.publish.then_publish"] });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/publish`);
  });

  it("names an approval of the team's menu that waits", async () => {
    publishPage({
      [`GET ${PREVIEW}`]: preview({ live: false }),
      [`GET ${REST}/menu`]: menuRead("waiting"),
    });
    const link = await screen.findByRole("link", { name: en["menu_approval.title"] });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/menu/approve`);
  });

  it("links to the translations still missing", async () => {
    publishPage({
      [`GET ${REST}/languages`]: {
        body: {
          languages: [
            { ...picked.body.languages[0], total: 5, approved: 3, missing: 2 },
            ...picked.body.languages.slice(1),
          ],
        },
      },
    });
    await drawn();
    fireEvent.click(await button("Publish"));
    const link = await screen.findByRole("link", { name: /^Kannada/ });
    expect(link.getAttribute("href")).toBe(`/r/${restA}/translations/kn`);
  });
});
