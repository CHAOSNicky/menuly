import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { membership, restA, sessionOf } from "@menuly/dashboard-shell/testing";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { routes } from "./routes";

// The upload of the printed menu by an Owner or Manager (D-202).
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

  it("says when the translation limit for today is reached", async () => {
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
