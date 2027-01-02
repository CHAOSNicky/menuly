import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { membership, restA, sessionOf } from "@menuly/dashboard-shell/testing";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { routes } from "./routes";

// The translations an Owner or Manager writes (D-202).
configure({ asyncUtilTimeout: 4000 });
beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  window.history.replaceState(null, "", "/");
});

const CAPS = [
  "dashboard.view",
  "content.approve",
  "translation.languages.select",
  "translation.approve",
];
const REST = `/api/restaurants/${restA}`;
const SHEET = `${REST}/translations/kn`;
const PATH = `/r/${restA}/translations/kn`;
const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
const hash = (n: number) => String(n % 10).repeat(64);

const words = { name: "ದೋಸೆ", description: "", portion: "", ingredients: [] as string[] };

const translation = (n: number, state: string, over: object = {}) => ({
  id: id(700 + n),
  state,
  version: 1,
  content_sha256: hash(n),
  source_changed: false,
  comment: null,
  only_editor_is_me: false,
  ...words,
  ...over,
});

const row = (n: number, english: string, over: object = {}) => ({
  subject_type: "item",
  subject_id: id(100 + n),
  label: null,
  source: { name: english, description: "", portion: "", ingredients: [] },
  source_sha256: hash(n + 1),
  live: null,
  open: null,
  ...over,
});

const sheet = {
  body: {
    waiting_for_english: 0,
    rows: [
      row(1, "Idli"),
      row(2, "Vada", { live: translation(2, "outdated", { source_changed: true }) }),
      row(3, "Upma", { open: translation(3, "draft") }),
    ],
  },
};

const languages = (...enabled: string[]) => ({
  body: {
    languages: ["kn", "hi", "ta"].map((locale) => ({
      locale,
      enabled: enabled.includes(locale),
      total: 3,
      approved: 0,
      outdated: 0,
      waiting: 0,
      missing: 3,
    })),
  },
});

function mount(
  path = PATH,
  extra: Record<string, Reply> = {},
  { caps = CAPS, access = "full" } = {},
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({
      kind: "restaurant",
      memberships: [membership(restA, "Cafe A", caps)],
    }),
    [`GET ${REST}`]: {
      body: {
        id: restA,
        display_name: "Cafe A",
        slug: "cafe-a",
        status: "active",
        dashboard_access: access,
        public_url: "https://cafe-a.menuly.localhost",
      },
    },
    [`GET ${REST}/languages`]: languages("kn", "ta"),
    [`GET ${SHEET}`]: sheet,
    ...extra,
  });
  renderAt(<DashboardApp app="restaurant" routes={routes} client={client} />, path);
  return seen;
}

const rowOf = async (english: string) =>
  (await screen.findByRole("heading", { level: 2, name: english })).closest("li") as HTMLElement;
const name = (li: HTMLElement) =>
  within(li).getByRole("textbox", { name: "Name in Kannada" }) as HTMLInputElement;

describe("the restaurant's translation sheet", () => {
  it("saves through the restaurant's own routes and says that the text goes live", async () => {
    const seen = mount(PATH, { [`PUT ${SHEET}`]: { body: translation(1, "approved") } });
    const idli = await rowOf("Idli");
    fireEvent.change(name(idli), { target: { value: "ಇಡ್ಲಿ" } });
    fireEvent.click(within(idli).getByRole("button", { name: en["translation.own.save"] }));
    expect(await screen.findByText(en["translation.saved"])).toBeDefined();
    expect(seen.find((r) => r.method === "PUT")?.path).toBe(SHEET);
    expect(seen.filter((r) => r.path.startsWith("/api/admin"))).toEqual([]);
    expect(screen.queryByRole("region", { name: en["change_request.title"] })).toBeNull();
  });

  it("offers Still correct on an outdated row", async () => {
    const seen = mount(PATH, { [`POST ${SHEET}/confirm`]: { status: 204 } });
    const vada = await rowOf("Vada");
    fireEvent.click(within(vada).getByRole("button", { name: en["translation.still_correct"] }));
    await waitFor(() => expect(seen.some((r) => r.method === "POST")).toBe(true));
    expect(seen.find((r) => r.method === "POST")?.path).toBe(`${SHEET}/confirm`);
  });

  it("offers a draft that waits to be made live", async () => {
    const seen = mount(PATH, { [`POST ${SHEET}/check`]: { status: 204 } });
    const upma = await rowOf("Upma");
    fireEvent.click(within(upma).getByRole("button", { name: en["translation.own.check"] }));
    await waitFor(() => expect(seen.some((r) => r.method === "POST")).toBe(true));
    expect(seen.find((r) => r.method === "POST")?.path).toBe(`${SHEET}/check`);
  });

  it("makes a checked row live with a save of the same text", async () => {
    const seen = mount(PATH, {
      [`GET ${SHEET}`]: {
        body: {
          waiting_for_english: 0,
          rows: [row(4, "Poori", { open: translation(4, "checked") })],
        },
      },
      [`PUT ${SHEET}`]: { body: translation(4, "approved") },
    });
    const poori = await rowOf("Poori");
    fireEvent.click(within(poori).getByRole("button", { name: en["translation.own.check"] }));
    await waitFor(() => expect(seen.some((r) => r.method === "PUT")).toBe(true));
    expect(seen.find((r) => r.method === "PUT")?.path).toBe(SHEET);
  });

  it("offers only the picked languages, with a way to pick others", async () => {
    mount();
    const nav = await screen.findByRole("navigation", { name: en["vocabulary.language"] });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((l) => l.textContent),
    ).toEqual(["Kannada", "Tamil"]);
    cleanup();
    mount(`/r/${restA}/translations/hi`);
    const pick = await screen.findByRole("link", { name: en["send_menu.pick_link"] });
    expect(pick.getAttribute("href")).toBe(`/r/${restA}/languages`);
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("lets a read-only restaurant read and change nothing", async () => {
    mount(PATH, {}, { access: "read_only" });
    const upma = await rowOf("Upma");
    expect(name(upma).readOnly).toBe(true);
    for (const li of [upma, await rowOf("Vada"), await rowOf("Idli")]) {
      expect(within(li).queryByRole("button")).toBeNull();
    }
    expect(screen.queryByRole("button", { name: /Make all live/ })).toBeNull();
  });

  it("asks before leaving with text that is not saved", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    mount();
    fireEvent.change(name(await rowOf("Idli")), { target: { value: "ಇಡ್ಲಿ" } });
    fireEvent.click(screen.getByRole("link", { name: en["translation.back"] }));
    expect(confirm).toHaveBeenCalledWith(en["translation.leave"]);
    expect(name(await rowOf("Idli")).value).toBe("ಇಡ್ಲಿ");
  });
});

describe("the Languages page", () => {
  it("links to the sheet of each picked language", async () => {
    mount(`/r/${restA}/languages`);
    const link = await screen.findByRole("link", { name: /Kannada/ });
    expect(link.getAttribute("href")).toBe(PATH);
    expect(screen.getByRole("link", { name: /Tamil/ })).toBeDefined();
    expect(screen.queryByRole("link", { name: /Hindi/ })).toBeNull();
  });
});
