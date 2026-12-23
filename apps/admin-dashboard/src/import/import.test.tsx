import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { RID, TEAM_CAPS, mount, setup } from "../testkit";
import { failureKey, fieldKey, rejectionKey } from "./codes";

setup();
afterEach(() => vi.unstubAllGlobals());

const CAPS = [...TEAM_CAPS, "restaurants.draft.edit"];
const ADMIN = `/api/admin/restaurants/${RID}`;
const IMPORTS = `${ADMIN}/menu-imports`;
const MID = "00000000-0000-0000-0000-0000000000f1";
const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
const UPLOAD_PATH = `/restaurants/${RID}/import`;
const CHECK_PATH = `${UPLOAD_PATH}/${MID}`;

const text = (
  field: string,
  locale: string,
  value: string,
  over: Record<string, unknown> = {},
) => ({
  field,
  position: 0,
  locale,
  text: value,
  origin: "printed",
  confidence: 1,
  box: [0.1, 0.2, 0.5, 0.3],
  state: "pending",
  doubtful: false,
  ...over,
});

function row(n: number, kind: "category" | "item", name: string, over: object = {}) {
  return {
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
    review_state: "pending",
    version: 1,
    texts: [text("name", "en", name)],
    ...over,
  };
}

const rows = () => [
  row(1, "category", "Dosa"),
  row(2, "item", "Idli"),
  row(3, "item", "Vada", {
    box: [0.2, 0.6, 0.7, 0.7],
    texts: [
      text("name", "en", "Vada"),
      text("name", "kn", "ವಡೆ", { doubtful: true, confidence: 0.4 }),
    ],
  }),
];

const detail = (over: object = {}) => ({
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
    rows: rows(),
    ...over,
  },
});

const check = (extra: Record<string, never> | object = {}) =>
  mount(
    CAPS,
    {
      [`GET ${IMPORTS}/${MID}`]: detail(),
      [`GET ${IMPORTS}/${MID}/translation-estimate`]: {
        body: { characters: {}, waiting_for_english: 0 },
      },
      ...extra,
    },
    CHECK_PATH,
  );

const choose = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name: new RegExp(`^${name}`) }));
const posts = (seen: { method: string }[]) => seen.filter((r) => r.method !== "GET");

describe("upload page", () => {
  const empty = { [`GET ${IMPORTS}`]: { body: { imports: [] } } };

  it("English cannot be unticked", async () => {
    mount(CAPS, empty, UPLOAD_PATH);
    const english = (await screen.findByRole("checkbox", { name: "English" })) as HTMLInputElement;
    expect([english.checked, english.disabled]).toEqual([true, true]);
    expect(screen.getByText(/English is always included/)).toBeDefined();
  });

  const chooseFile = async (file: File) =>
    fireEvent.change(await screen.findByLabelText("Photos or a PDF of the menu"), {
      target: { files: [file] },
    });

  it("refuses a HEIC file before sending it", async () => {
    const seen = mount(CAPS, empty, UPLOAD_PATH);
    await chooseFile(new File(["x"], "IMG_1.HEIC", { type: "image/heic" }));
    expect(await screen.findByText(en["menuImport.error.heic_not_supported"])).toBeDefined();
    expect(posts(seen)).toEqual([]);
  });

  const uploaded = (pages: number, left: number) => ({
    ...empty,
    [`POST ${ADMIN}/uploads`]: {
      status: 201,
      body: { asset_id: id(900), url: "https://files.example.test/", fields: { key: "k" } },
    },
    [`POST ${ADMIN}/uploads/${id(900)}/complete`]: { status: 202 },
    [`GET ${ADMIN}/uploads/${id(900)}`]: {
      body: { asset_id: id(900), state: "valid", rejection_reason: null, page_count: pages },
    },
    [`GET ${IMPORTS}/estimate`]: {
      body: {
        pages,
        characters_from: pages * 300,
        characters_to: pages * 1500,
        pages_left: left,
      },
    },
  });
  const jpeg = () => new File(["x"], "menu.jpg", { type: "image/jpeg" });

  it("shows the limit with the way to type by hand", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
    mount(CAPS, uploaded(5, 2), UPLOAD_PATH);
    await chooseFile(jpeg());
    expect(await screen.findByText(/Typing the menu by hand still works/)).toBeDefined();
    const link = screen.getByRole("link", { name: "Type the menu by hand" });
    expect(link.getAttribute("href")).toBe(`/restaurants/${RID}/menu`);
    const start = screen.getByRole("button", { name: "Start reading" }) as HTMLButtonElement;
    expect(start.disabled).toBe(true);
  });

  it("sends the file to storage, then starts with the ticked languages", async () => {
    const sent: string[] = [];
    vi.stubGlobal("fetch", async (url: string) => {
      sent.push(url);
      return new Response(null, { status: 204 });
    });
    const seen = mount(
      CAPS,
      {
        ...uploaded(1, 30),
        [`POST ${IMPORTS}`]: { status: 201, body: { id: MID, state: "uploaded" } },
        [`GET ${IMPORTS}/${MID}`]: detail(),
        [`GET ${IMPORTS}/${MID}/translation-estimate`]: {
          body: { characters: {}, waiting_for_english: 0 },
        },
      },
      UPLOAD_PATH,
    );
    await chooseFile(jpeg());
    expect(await screen.findByText(/about 300 to 1500/)).toBeDefined();
    fireEvent.click(screen.getByRole("checkbox", { name: "Kannada" }));
    fireEvent.click(screen.getByRole("button", { name: "Start reading" }));
    await screen.findByRole("heading", { level: 1, name: "Check what was read" });
    expect(sent).toEqual(["https://files.example.test/"]);
    expect(seen.find((r) => r.method === "POST" && r.path === IMPORTS)?.body).toEqual({
      asset_ids: [id(900)],
      locales: ["en", "kn"],
    });
  });
});

describe("check page", () => {
  it("choosing a dish marks its box", async () => {
    check();
    await choose("Vada");
    const mark = screen.getByTestId("mark");
    expect([mark.style.left, mark.style.top, mark.style.width]).toEqual(["20%", "60%", "50%"]);
  });

  it("a doubtful field has its label", async () => {
    check();
    await choose("Vada");
    const field = screen.getByRole("textbox", { name: "Name in Kannada" });
    expect(field.getAttribute("lang")).toBe("kn");
    const note = document.getElementById(field.getAttribute("aria-describedby") ?? "");
    expect(note?.textContent).toContain("Check this");
  });

  it("no control accepts several rows", async () => {
    check();
    await choose("Idli");
    expect(screen.getAllByRole("button", { name: /accept/i })).toHaveLength(1);
    expect(screen.queryByRole("button", { name: /all/i })).toBeNull();
  });

  it("accepts one row with what was typed and moves to the next", async () => {
    const seen = check({
      [`PATCH ${IMPORTS}/${MID}/rows/${id(2)}`]: {
        body: row(2, "item", "Idly", { review_state: "accepted", version: 2 }),
      },
    });
    await choose("Idli");
    fireEvent.change(screen.getByRole("textbox", { name: "Name in English" }), {
      target: { value: "Idly" },
    });
    fireEvent.submit(screen.getByRole("form", { name: "Idly" }));
    await waitFor(() =>
      expect(
        (screen.getByRole("textbox", { name: "Name in English" }) as HTMLInputElement).value,
      ).toBe("Vada"),
    );
    expect(posts(seen).map((r) => (r as { body?: unknown }).body)).toEqual([
      {
        version: 1,
        review_state: "accepted",
        texts: [{ field: "name", position: 0, locale: "en", text: "Idly" }],
      },
    ]);
  });

  it("keeps the typed text after a conflict and says why", async () => {
    check({ [`PATCH ${IMPORTS}/${MID}/rows/${id(2)}`]: problem(409, "version_conflict") });
    await choose("Idli");
    const name = () => screen.getByRole("textbox", { name: "Name in English" }) as HTMLInputElement;
    fireEvent.change(name(), { target: { value: "Idly" } });
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    expect(await screen.findByText(/changed meanwhile/)).toBeDefined();
    expect(name().value).toBe("Idly");
  });

  it("names the field a refusal is about", async () => {
    check({
      [`PATCH ${IMPORTS}/${MID}/rows/${id(2)}`]: problem(422, "validation", {
        category_row_id: "category_not_accepted",
      }),
    });
    await choose("Idli");
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    expect(await screen.findByText("Accept the section of this dish first.")).toBeDefined();
  });

  it("shows the exact characters before translating", async () => {
    const seen = check({
      [`GET ${IMPORTS}/${MID}/translation-estimate`]: {
        body: { characters: { kn: 42 }, waiting_for_english: 2 },
      },
      [`POST ${IMPORTS}/${MID}/translate`]: { status: 202 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Translate. Characters: 42" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(screen.getByText(/after their English is accepted: 2/)).toBeDefined();
  });

  it("shows why a page failed and offers to try again", async () => {
    const seen = check({
      [`GET ${IMPORTS}/${MID}`]: detail({
        state: "failed",
        rows: [],
        pages: [{ ...detail().body.pages[0], state: "failed", error: "provider_unavailable" }],
      }),
      [`POST ${IMPORTS}/${MID}/retry`]: { body: { id: MID, state: "reading" } },
    });
    const failed = await screen.findByText(/The reading service did not answer/);
    const section = failed.closest("section") as HTMLElement;
    expect(within(section).getByRole("link").textContent).toBe("Type the menu by hand");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
  });
});

// The kannada and menuImport tests of @menuly/i18n hold every key to its four languages.
describe("failure codes", () => {
  it("every code of the server has its own text", () => {
    const codes = {
      failure: [
        "daily_page_limit",
        "provider_rate_limited",
        "provider_unavailable",
        "provider_refused",
        "provider_not_configured",
        "page_missing",
        "read_failed",
        "translate_failed",
      ].map(failureKey),
      rejection: [
        "too_large",
        "wrong_type",
        "heic_not_supported",
        "too_many_pixels",
        "too_many_pages",
        "password_protected",
        "unreadable",
      ].map(rejectionKey),
      field: [
        "name_required",
        "too_long",
        "text_too_long",
        "invalid",
        "text_invalid",
        "wrong_script",
        "label_required",
        "label_duplicate",
        "amount_invalid",
        "entries_count",
        "category_not_accepted",
      ].map(fieldKey),
    };
    for (const keys of Object.values(codes)) {
      for (const key of keys) expect(en[key]).toBeTruthy();
      expect(keys).not.toContain("menuImport.field.other");
    }
  });
});
