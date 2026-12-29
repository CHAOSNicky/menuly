import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { RID, TEAM_CAPS, mount, setup } from "../testkit";

setup();
afterEach(() => vi.restoreAllMocks());

const CAPS = [...TEAM_CAPS, "translation.review", "review.request.send"];
const ADMIN = `/api/admin/restaurants/${RID}`;
const SHEET = `GET ${ADMIN}/translations/kn`;
const SAVE = `PUT ${ADMIN}/translations/kn`;
const post = (what: string) => `POST ${ADMIN}/translations/kn/${what}`;
const PATH = `/restaurants/${RID}/translations/kn`;
const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
const hash = (n: number) => String(n % 10).repeat(64);

const text = (over: Record<string, unknown> = {}) => ({
  name: "",
  description: "",
  portion: "",
  ingredients: [] as string[],
  ...over,
});

function translation(n: number, state: string, over: Record<string, unknown> = {}) {
  return {
    id: id(700 + n),
    state,
    version: 1,
    content_sha256: hash(n),
    source_changed: false,
    comment: null,
    only_editor_is_me: false,
    ...text({ name: "ದೋಸೆ" }),
    ...over,
  };
}

function row(n: number, english: string, over: Record<string, unknown> = {}) {
  return {
    subject_type: "item",
    subject_id: id(100 + n),
    label: null,
    source: text({ name: english }),
    source_sha256: hash(n + 1),
    live: null,
    open: null,
    ...over,
  };
}

const sheet = (rows: unknown[], over: Record<string, unknown> = {}) => ({
  body: { waiting_for_english: 0, rows, ...over },
});

const field = (english: string, name: string) =>
  within(rowOf(english)).getByRole("textbox", { name }) as HTMLInputElement;
const rowOf = (english: string) =>
  screen.getByRole("heading", { level: 2, name: english }).closest("li") as HTMLElement;
const loaded = (english: string) => screen.findByRole("heading", { level: 2, name: english });
const posts = (seen: { method: string; path: string }[]) => seen.filter((r) => r.method !== "GET");
const button = (english: string, name: string | RegExp) =>
  within(rowOf(english)).getByRole("button", { name }) as HTMLButtonElement;

describe("translation sheet", () => {
  it("only fields the English has", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", {
            source: text({ name: "Masala Dosa", ingredients: ["Rice", "Potato"] }),
          }),
        ]),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    expect(field("Masala Dosa", "Name in Kannada").value).toBe("");
    expect(field("Masala Dosa", "Kannada for Rice")).toBeDefined();
    expect(field("Masala Dosa", "Kannada for Potato")).toBeDefined();
    expect(within(rowOf("Masala Dosa")).queryByRole("textbox", { name: /Description/ })).toBeNull();
    expect(within(rowOf("Masala Dosa")).queryByRole("textbox", { name: /Portion/ })).toBeNull();
    expect(within(rowOf("Masala Dosa")).getByText("Missing")).toBeDefined();
  });

  it("the restaurant comes with a name, a description and a slogan", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "E2E Cafe", {
            subject_type: "restaurant",
            source: text({ name: "E2E Cafe", description: "Home food", portion: "Fresh" }),
          }),
        ]),
      },
      PATH,
    );
    await loaded("E2E Cafe");
    expect(within(rowOf("E2E Cafe")).getByText("Restaurant")).toBeDefined();
    expect(field("E2E Cafe", "Name in Kannada").value).toBe("");
    expect(field("E2E Cafe", "Description in Kannada")).toBeDefined();
    expect(field("E2E Cafe", "Slogan in Kannada")).toBeDefined();
    expect(within(rowOf("E2E Cafe")).queryByRole("textbox", { name: /Portion/ })).toBeNull();
  });

  it("translated inputs carry lang", async () => {
    mount(CAPS, { [SHEET]: sheet([row(1, "Masala Dosa")]) }, PATH);
    await loaded("Masala Dosa");
    expect(field("Masala Dosa", "Name in Kannada").getAttribute("lang")).toBe("kn");
    expect(
      screen.getByRole("heading", { level: 2, name: "Masala Dosa" }).getAttribute("lang"),
    ).toBe("en");
  });

  it("typed text survives a source change", async () => {
    let reads = 0;
    const seen = mount(
      CAPS,
      {
        [SHEET]: () => {
          reads += 1;
          return sheet([row(1, reads === 1 ? "Masala Dosa" : "Ghee Dosa")]);
        },
        [SAVE]: problem(409, "source_changed"),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.change(field("Masala Dosa", "Name in Kannada"), { target: { value: "ಮಸಾಲೆ ದೋಸೆ" } });
    fireEvent.click(button("Masala Dosa", "Save"));
    await loaded("Ghee Dosa");
    expect(field("Ghee Dosa", "Name in Kannada").value).toBe("ಮಸಾಲೆ ದೋಸೆ");
    expect((await screen.findByRole("alert")).textContent).toContain("The English changed");
    expect(posts(seen)[0]).toMatchObject({ body: { source_sha256: hash(2), version: 0 } });
  });

  it("mark as checked disabled with unsaved text", async () => {
    const seen = mount(
      CAPS,
      {
        [SHEET]: sheet([row(1, "Masala Dosa", { open: translation(1, "draft") })]),
        [post("check")]: { status: 204 },
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.change(field("Masala Dosa", "Name in Kannada"), { target: { value: "ಹೊಸ" } });
    expect(button("Masala Dosa", "Mark as checked").disabled).toBe(true);
    expect(screen.queryByRole("button", { name: "Mark as checked (1)" })).toBeNull();
    fireEvent.change(field("Masala Dosa", "Name in Kannada"), { target: { value: "ದೋಸೆ" } });
    fireEvent.click(button("Masala Dosa", "Mark as checked"));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({
      body: { translations: [{ id: id(701), content_sha256: hash(1) }] },
    });
  });

  it("the team checks: it approves and sends nothing", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", { open: translation(1, "checked", { only_editor_is_me: true }) }),
          row(2, "Idli", { open: translation(2, "draft") }),
        ]),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    expect(button("Idli", "Mark as checked")).toBeDefined();
    expect(screen.queryByRole("button", { name: /^Approve( |$)|Send for approval/ })).toBeNull();
    expect(screen.queryByText(/approves Kannada/)).toBeNull();
  });

  it("a language the menu does not show is said", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([row(1, "Masala Dosa")]),
        [SAVE]: problem(409, "language_not_picked"),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.change(field("Masala Dosa", "Name in Kannada"), { target: { value: "ದೋಸೆ" } });
    fireEvent.click(button("Masala Dosa", "Save"));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "The menu does not show this language.",
    );
    expect(field("Masala Dosa", "Name in Kannada").value).toBe("ದೋಸೆ");
  });

  it("still correct on an outdated row", async () => {
    const seen = mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", {
            live: translation(1, "outdated", { source_changed: true, name: "ಹಳೆಯ ದೋಸೆ" }),
          }),
        ]),
        [post("confirm")]: { status: 204 },
      },
      PATH,
    );
    await loaded("Masala Dosa");
    expect(within(rowOf("Masala Dosa")).getByText("Outdated")).toBeDefined();
    expect(field("Masala Dosa", "Name in Kannada").value).toBe("ಹಳೆಯ ದೋಸೆ");
    fireEvent.click(button("Masala Dosa", "Still correct"));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({
      body: { translations: [{ id: id(701), content_sha256: hash(1), source_sha256: hash(2) }] },
    });
  });

  it("a draft whose English changed waits for a new save", async () => {
    const seen = mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", { open: translation(1, "draft", { source_changed: true }) }),
          row(2, "Plain Dosa", { open: translation(2, "draft") }),
        ]),
        [SAVE]: { status: 200, body: translation(1, "draft") },
      },
      PATH,
    );
    await loaded("Masala Dosa");
    expect(screen.getByRole("button", { name: "Mark as checked (1)" })).toBeDefined();
    expect(button("Masala Dosa", "Mark as checked").disabled).toBe(true);
    expect(button("Plain Dosa", "Mark as checked").disabled).toBe(false);
    expect(button("Plain Dosa", "Save").disabled).toBe(true);
    fireEvent.click(button("Masala Dosa", "Save"));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({ body: { name: "ದೋಸೆ", source_sha256: hash(2) } });
  });

  it("an outdated translation saves without the field the English lost", async () => {
    const seen = mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", {
            live: translation(1, "outdated", { source_changed: true, description: "ಗರಿಗರಿ" }),
          }),
        ]),
        [SAVE]: { status: 200, body: translation(1, "draft") },
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.click(button("Masala Dosa", "Save"));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({ body: { name: "ದೋಸೆ", description: "" } });
  });

  it("a refused Still correct is said on the row", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", { live: translation(1, "outdated", { source_changed: true }) }),
        ]),
        [post("confirm")]: problem(422, "validation", {
          "translations[0].ingredients": "ingredients_count",
        }),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.click(button("Masala Dosa", "Still correct"));
    const alert = await within(rowOf("Masala Dosa")).findByRole("alert");
    expect(alert.textContent).toBe("The English changed. Edit the translation and save it.");
  });

  it("discard asks first", async () => {
    const seen = mount(
      CAPS,
      {
        [SHEET]: sheet([row(1, "Masala Dosa", { open: translation(1, "draft") })]),
        [post("discard")]: { status: 204 },
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.click(button("Masala Dosa", "Discard"));
    expect(posts(seen).length).toBe(0);
    fireEvent.click(button("Masala Dosa", "Yes, discard"));
    await waitFor(() => expect(posts(seen).length).toBe(1));
  });

  it("mark all as checked sends each hash of the complete drafts", async () => {
    const seen = mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", { open: translation(1, "draft") }),
          row(2, "Idli", { open: translation(2, "draft") }),
          row(3, "Vada", { open: translation(3, "draft", { name: "" }) }),
        ]),
        [post("check")]: { status: 204 },
      },
      PATH,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Mark as checked (2)" }));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({
      body: {
        translations: [
          { id: id(701), content_sha256: hash(1) },
          { id: id(702), content_sha256: hash(2) },
        ],
      },
    });
  });

  it("mark all as checked names at most 300", async () => {
    const rows = Array.from({ length: 301 }, (_, i) =>
      row(i, `Dish ${i}`, { open: translation(i, "draft") }),
    );
    const seen = mount(CAPS, { [SHEET]: sheet(rows), [post("check")]: { status: 204 } }, PATH);
    fireEvent.click(await screen.findByRole("button", { name: "Mark as checked (300)" }));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    const sent = posts(seen)[0] as { body?: { translations: { id: string }[] } };
    expect(sent.body?.translations.length).toBe(300);
    expect(sent.body?.translations[0]?.id).toBe(id(700));
  }, 30000);

  it("filters count", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet(
          [
            row(1, "Masala Dosa", { open: translation(1, "draft") }),
            row(2, "Idli", { live: translation(2, "approved") }),
            row(3, "Vada"),
          ],
          { waiting_for_english: 2 },
        ),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    expect(screen.getByText("Items waiting for English approval: 2.")).toBeDefined();
    for (const name of ["All (3)", "Missing (1)", "Draft (1)", "Approved (1)", "Outdated (0)"]) {
      expect(screen.getByRole("button", { name })).toBeDefined();
    }
    fireEvent.click(screen.getByRole("button", { name: "Missing (1)" }));
    expect(screen.queryByRole("heading", { level: 2, name: "Masala Dosa" })).toBeNull();
    expect(screen.getByRole("heading", { level: 2, name: "Vada" })).toBeDefined();
  });

  it("wrong script error at its field", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([row(1, "Masala Dosa")]),
        [SAVE]: problem(422, "validation", { name: "wrong_script" }),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    fireEvent.change(field("Masala Dosa", "Name in Kannada"), { target: { value: "दोसा" } });
    fireEvent.click(button("Masala Dosa", "Save"));
    expect(
      await within(rowOf("Masala Dosa")).findByText(
        "Use this language's script or English letters.",
      ),
    ).toBeDefined();
    expect(field("Masala Dosa", "Name in Kannada").getAttribute("aria-invalid")).toBe("true");
  });

  it("shows the comment of a row sent back", async () => {
    mount(
      CAPS,
      {
        [SHEET]: sheet([
          row(1, "Masala Dosa", {
            open: translation(1, "changes_requested", { comment: "Use the local word" }),
          }),
        ]),
      },
      PATH,
    );
    await loaded("Masala Dosa");
    expect(within(rowOf("Masala Dosa")).getByText(/Use the local word/)).toBeDefined();
  });

  it("leaving with unsaved text asks first", async () => {
    mount(CAPS, { [SHEET]: sheet([row(1, "Masala Dosa")]) }, PATH);
    await loaded("Masala Dosa");
    fireEvent.change(field("Masala Dosa", "Name in Kannada"), { target: { value: "ದೋಸೆ" } });
    const ask = vi.spyOn(window, "confirm").mockReturnValue(false);
    fireEvent.click(screen.getByRole("link", { name: "Hindi" }));
    expect(ask).toHaveBeenCalledTimes(1);
    expect(field("Masala Dosa", "Name in Kannada").value).toBe("ದೋಸೆ");
  });

  it("empty menu", async () => {
    mount(CAPS, { [SHEET]: sheet([]) }, PATH);
    expect(await screen.findByText("There is nothing to translate yet.")).toBeDefined();
  });

  it.each([
    ["Support", ["restaurants.access_all"]],
    ["Photographer", []],
  ])("%s has no way to the sheet", async (_, caps) => {
    mount(caps, {}, PATH);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
  });
});
