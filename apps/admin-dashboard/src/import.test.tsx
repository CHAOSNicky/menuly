import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { RID, TEAM_CAPS, mount, setup } from "./testkit";
import { failureKey, fieldKey, rejectionKey } from "@menuly/menu-import";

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

const menu = (onboarding: "open" | "waiting" | "ended") => ({
  body: {
    settings: {
      tax_display: "not_specified",
      unavailable_default: "show",
      search_indexable: true,
      version: 1,
    },
    categories: [],
    onboarding,
  },
});

const picked = (...enabled: string[]) => ({
  body: {
    languages: ["kn", "hi", "ta"].map((locale) => ({
      locale,
      enabled: enabled.includes(locale),
      total: 0,
      approved: 0,
      outdated: 0,
      waiting: 0,
      missing: 0,
    })),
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
      [`GET ${ADMIN}/menu`]: menu("open"),
      ...extra,
    },
    CHECK_PATH,
  );

const choose = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name: new RegExp(`^${name}`) }));
const posts = (seen: { method: string }[]) => seen.filter((r) => r.method !== "GET");

describe("upload page", () => {
  const empty = {
    [`GET ${IMPORTS}`]: { body: { imports: [] } },
    [`GET ${ADMIN}/languages`]: picked(),
  };

  it("ticks the restaurant's saved languages at the start", async () => {
    mount(CAPS, { ...empty, [`GET ${ADMIN}/languages`]: picked("kn", "ta") }, UPLOAD_PATH);
    const box = (name: string) => screen.getByRole("checkbox", { name }) as HTMLInputElement;
    await screen.findByRole("checkbox", { name: "Kannada" });
    await waitFor(() => expect(box("Kannada").checked).toBe(true));
    expect(["English", "Hindi", "Tamil"].map((n) => box(n).checked)).toEqual([true, false, true]);
  });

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

  it("says why nothing can start when the pages cannot be counted", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
    const ready = uploaded(1, 30);
    let failing = true;
    mount(
      CAPS,
      {
        ...ready,
        [`GET ${IMPORTS}/estimate`]: () =>
          failing ? problem(500, "internal") : ready[`GET ${IMPORTS}/estimate`],
      },
      UPLOAD_PATH,
    );
    await chooseFile(jpeg());
    expect(await screen.findByText("The pages could not be counted.")).toBeDefined();
    failing = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(/Pages left today: 30/)).toBeDefined();
  });

  it("keeps waiting for a slow check and says so", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
      const upload = `GET ${ADMIN}/uploads/${id(900)}`;
      const ready: Record<string, object> = uploaded(1, 30);
      let answer = { body: { asset_id: id(900), state: "pending" } } as object;
      mount(CAPS, { ...ready, [upload]: () => answer }, UPLOAD_PATH);
      await chooseFile(jpeg());
      await screen.findByText("Checking the file…");
      await vi.advanceTimersByTimeAsync(130_000);
      expect(screen.getByText(/Still checking the file/)).toBeDefined();
      answer = ready[upload] ?? {};
      await vi.advanceTimersByTimeAsync(2000);
      expect(await screen.findByText("Ready. Pages: 1")).toBeDefined();
    } finally {
      vi.useRealTimers();
    }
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

  const body = (seen: { method: string }[], n: number) =>
    (posts(seen)[n] as { body?: Record<string, unknown> } | undefined)?.body;
  const PATCH_IDLI = `PATCH ${IMPORTS}/${MID}/rows/${id(2)}`;
  const type = (name: string, value: string) =>
    fireEvent.change(screen.getByRole("textbox", { name }), { target: { value } });

  it("shows a draft that arrives while typing, and sends it only after a look", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      let answer = detail({ translating: true });
      const seen = check({
        [`GET ${IMPORTS}/${MID}`]: () => answer,
        [PATCH_IDLI]: problem(409, "version_conflict"),
      });
      await choose("Idli");
      type("Name in English", "Idly");
      const idli = row(2, "item", "Idli", {
        version: 2,
        texts: [text("name", "en", "Idli"), text("name", "kn", "ಇಡ್ಲಿ", { origin: "ai_draft" })],
      });
      answer = detail({ rows: [rows()[0], idli, rows()[2]] });
      await vi.advanceTimersByTimeAsync(2100);
      const kannada = () =>
        (screen.getByRole("textbox", { name: "Name in Kannada" }) as HTMLInputElement).value;
      await waitFor(() => expect(kannada()).toBe("ಇಡ್ಲಿ"));
      // Typing on does not make the draft theirs: a colleague's correction still shows.
      type("Name in English", "Idly");
      type("Name in English", "Idlly");
      idli.version = 3;
      idli.texts = [text("name", "en", "Idli"), text("name", "kn", "ಇಡ್ಡಲಿ", { origin: "human" })];
      fireEvent.click(screen.getByRole("button", { name: "Accept" }));
      await screen.findByText(/changed meanwhile/);
      expect(body(seen, 0)?.["version"]).toBe(1);
      await waitFor(() => expect(kannada()).toBe("ಇಡ್ಡಲಿ"));
      fireEvent.click(await screen.findByRole("button", { name: "Accept" }));
      await waitFor(() => expect(posts(seen)).toHaveLength(2));
      expect(body(seen, 1)).toEqual({
        version: 3,
        review_state: "accepted",
        texts: [{ field: "name", position: 0, locale: "en", text: "Idlly" }],
      });
    } finally {
      vi.useRealTimers();
    }
  });

  it("asks for a section instead of keeping the old one", async () => {
    const seen = check();
    await choose("Idli");
    fireEvent.change(screen.getByRole("combobox", { name: "Section of this dish" }), {
      target: { value: "" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    expect(await screen.findByText("Choose the section of this dish.")).toBeDefined();
    expect(posts(seen)).toHaveLength(0);
  });

  it("sends no line breaks, and no own label beside a standard one", async () => {
    const seen = check({ [PATCH_IDLI]: { body: row(2, "item", "Idli", { version: 2 }) } });
    await choose("Idli");
    type("Description in English", "Soft\nand white ");
    type("Label of price 1 in English", "Halff");
    fireEvent.change(screen.getByRole("combobox", { name: "Label of price 1" }), {
      target: { value: "half" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(body(seen, 0)).toEqual({
      version: 1,
      review_state: "accepted",
      texts: [{ field: "description", position: 0, locale: "en", text: "Soft and white" }],
      price_mode: "listed",
      prices: [{ label_code: "half", amount_paise: 4000 }],
    });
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

describe("adding to the menu", () => {
  const accepted = () => [
    row(1, "category", "Dosa", { review_state: "accepted" }),
    row(2, "item", "Idli", { review_state: "accepted" }),
    row(3, "item", "Vada"),
  ];
  const result = {
    body: {
      state: "applied",
      sections: 1,
      dishes: 1,
      translations: 0,
      translations_not_added: 0,
      not_added: [{ row_id: id(3), reason: "not_checked" }],
    },
  };
  const addButton = async () =>
    (await screen.findByRole("button", { name: "Add to the menu" })) as HTMLButtonElement;
  // It waits until the onboarding state is read.
  const ready = async () => {
    const button = await addButton();
    await waitFor(() => expect(button.disabled).toBe(false));
    return button;
  };

  it("says what goes and what stays, asks first, then names what was not added", async () => {
    const confirm = vi.fn(() => false);
    vi.stubGlobal("confirm", confirm);
    const seen = check({
      [`GET ${IMPORTS}/${MID}`]: detail({ rows: accepted() }),
      [`POST ${IMPORTS}/${MID}/apply`]: result,
    });
    const add = await ready();
    expect(screen.getByText("Dishes to add: 1.")).toBeDefined();
    expect(screen.getByText(/Rows that stay out: 1/)).toBeDefined();
    fireEvent.click(add);
    expect(posts(seen)).toEqual([]);
    confirm.mockReturnValue(true);
    fireEvent.click(add);
    expect(await screen.findByText(/Added\. Dishes: 1\. New sections: 1\./)).toBeDefined();
    expect(screen.getByText("Vada: not checked")).toBeDefined();
    expect(screen.getByText(en["menuImport.add.draft_note"])).toBeDefined();
    expect(posts(seen)).toHaveLength(1);
  });

  it("has nothing to add until a dish or section is accepted", async () => {
    check();
    expect((await addButton()).disabled).toBe(true);
    expect(screen.getByText(en["menuImport.add.nothing"])).toBeDefined();
  });

  it("after onboarding waits for the restaurant's request and names it", async () => {
    vi.stubGlobal("confirm", () => true);
    const seen = check({
      [`GET ${IMPORTS}/${MID}`]: detail({ rows: accepted() }),
      [`GET ${ADMIN}/menu`]: menu("ended"),
      [`GET ${ADMIN}/change-requests/current`]: {
        body: {
          change_requests: [
            {
              id: id(700),
              asked_by: "The Owner",
              asked_via: "phone",
              asked_at: "2026-12-23T05:00:00Z",
              expires_at: "2099-01-01T00:00:00Z",
              recorded_by: id(701),
              recorded_by_name: "Test User",
              recorded_at: "2026-12-23T05:00:00Z",
              note: "Asked on the phone.",
            },
          ],
        },
      },
      [`POST ${IMPORTS}/${MID}/apply`]: result,
    });
    await screen.findByText(/The Owner/);
    fireEvent.click(await ready());
    await screen.findByText(/Added\. Dishes: 1/);
    expect(seen.find((r) => r.method === "POST")?.changeRequest).toBe(id(700));
  });

  it("cannot add without a request after onboarding", async () => {
    check({
      [`GET ${IMPORTS}/${MID}`]: detail({ rows: accepted() }),
      [`GET ${ADMIN}/menu`]: menu("ended"),
      [`GET ${ADMIN}/change-requests/current`]: { body: { change_requests: [] } },
    });
    await screen.findByRole("region", { name: en["change_request.title"] });
    expect((await addButton()).disabled).toBe(true);
  });

  it("names the row the menu refuses", async () => {
    vi.stubGlobal("confirm", () => true);
    check({
      [`GET ${IMPORTS}/${MID}`]: detail({ rows: accepted() }),
      [`POST ${IMPORTS}/${MID}/apply`]: problem(422, "validation", {
        [`rows.${id(2)}.name_en`]: "text_too_long",
      }),
    });
    fireEvent.click(await ready());
    expect(await screen.findByText(/“Idli” could not be added: This is too long\./)).toBeDefined();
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

describe("the team's upload", () => {
  it("has no diet or allergen fields: only the restaurant types them", async () => {
    check();
    await choose("Vada");
    expect(screen.getByLabelText("Name in English")).toBeDefined();
    expect(screen.queryByLabelText(en["item.dietary"])).toBeNull();
    expect(screen.queryByRole("group", { name: en["allergen.title"] })).toBeNull();
  });
});
