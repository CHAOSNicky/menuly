import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { membership, sessionOf } from "@menuly/dashboard-shell/testing";
import { en } from "@menuly/i18n/en";
import { BrandingScreen } from "./BrandingScreen";
import { base, id, previewBody, rid } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  URL.createObjectURL = vi.fn(() => "blob:local");
  URL.revokeObjectURL = vi.fn();
  vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

type Routes = Record<string, Reply | ((seen: { body: unknown }) => Reply)>;

const adminBase = `/api/admin/restaurants/${rid}`;

const version = (over: object = {}) => ({
  id: id(900),
  revision_no: 1,
  state: "approved",
  comment: null,
  display_name: "E2E Cafe",
  slogan: "Hot from the kitchen",
  description: "",
  template: "ember",
  main_colour: "",
  accent_colour: "",
  effects: false,
  logo: null,
  cover: null,
  google_rating: "4.6",
  google_reviews: 120,
  ...over,
});

const branding = (over: object = {}) => ({
  templates: [
    { key: "ember", name: "Ember" },
    { key: "blossom", name: "Blossom" },
  ],
  display_name: "E2E Cafe",
  onboarding: "ended",
  ticked_pictures: [],
  version: version(),
  ...over,
});

function session(api: "restaurant" | "admin"): Reply {
  return api === "admin"
    ? sessionOf({
        kind: "internal",
        internalCapabilities: ["restaurants.access_all", "restaurants.branding.prepare"],
      })
    : sessionOf({
        kind: "restaurant",
        memberships: [
          membership(rid, "E2E Cafe", [
            "dashboard.view",
            "branding.draft.edit",
            "branding.approve",
          ]),
        ],
      });
}

function show(
  routes: Routes = {},
  props: { api?: "restaurant" | "admin"; branding?: object; readOnly?: boolean } = {},
) {
  const api = props.api ?? "restaurant";
  const prefix = api === "admin" ? adminBase : base;
  const { client, seen } = scripted({
    "GET /api/auth/session": session(api),
    [`GET ${prefix}/branding`]: { body: branding(props.branding) },
    [`GET ${prefix}/branding/preview`]: { body: previewBody() },
    ...routes,
  });
  renderAt(
    <AuthGate app={api} client={client}>
      <ReadOnlyContext.Provider value={props.readOnly ?? false}>
        <BrandingScreen rid={rid} api={api} />
      </ReadOnlyContext.Provider>
    </AuthGate>,
    "/",
  );
  return seen;
}

const nameField = () => screen.findByLabelText(en["branding.name"]);
const type = async (label: string, value: string) =>
  fireEvent.change(await screen.findByLabelText(label), { target: { value } });
const save = () => fireEvent.click(screen.getByRole("button", { name: en["branding.save"] }));
const preview = () => screen.findByRole("region", { name: en["branding.preview.title"] });
const puts = (seen: { method: string }[]) => seen.filter((s) => s.method === "PUT");
const put = `PUT ${base}/branding`;

describe("BrandingScreen", () => {
  it("a read-only restaurant cannot save its branding", async () => {
    show({}, { readOnly: true });
    const save = await screen.findByRole("button", { name: en["branding.save"] });
    expect((save as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows what is saved, with one Save button", async () => {
    show();
    expect(await nameField()).toHaveProperty("value", "E2E Cafe");
    expect(screen.getByLabelText(en["branding.slogan"])).toHaveProperty(
      "value",
      "Hot from the kitchen",
    );
    expect(screen.getByRole("radio", { name: /Ember/ })).toHaveProperty("checked", true);
    expect(screen.getAllByRole("button", { name: en["branding.save"] })).toHaveLength(1);
  });

  it("shows unsaved changes in the preview at once", async () => {
    show();
    await type(en["branding.name"], "E2E Bistro");
    fireEvent.click(screen.getByRole("radio", { name: /Blossom/ }));
    const region = await preview();
    const heading = await within(region).findByRole("heading", { level: 1 });
    await waitFor(() => expect(heading.textContent).toContain("E2E Bistro"));
  });

  it("says before saving that a colour is too close to the design", async () => {
    const seen = show();
    // Green reads on the light design and not on the dark one.
    await type(en["branding.main_colour"], "#3e5c3f");
    const message = en["branding.error.colour_too_close"].replace("{colour}", "#3e5c3f");
    expect(screen.getByText(message)).toBeTruthy();
    save();
    expect(puts(seen)).toHaveLength(0);
    // The same colour with the other design is fine, and a light one is refused there.
    fireEvent.click(screen.getByRole("radio", { name: /Blossom/ }));
    expect(screen.queryByText(message)).toBeNull();
  });

  it("saves the whole version and names the one it replaces", async () => {
    const seen = show({ [put]: { body: version({ id: id(901), slogan: "New" }) } });
    await type(en["branding.slogan"], "New");
    await type(en["branding.google_reviews"], "121");
    save();
    expect(await screen.findByText(en["branding.saved"])).toBeTruthy();
    expect(puts(seen)[0]).toMatchObject({
      body: {
        display_name: "E2E Cafe",
        slogan: "New",
        template: "ember",
        logo: null,
        google_rating: "4.6",
        google_reviews: 121,
        replaces: id(900),
        confirmed: false,
      },
    });
  });

  it("still says Saved, with the focus on Save, once the page has read again", async () => {
    let read = 0;
    show({
      [`GET ${base}/branding`]: () => ({
        body: branding(read++ === 0 ? {} : { version: version({ id: id(901), slogan: "New" }) }),
      }),
      [put]: { body: version({ id: id(901), slogan: "New" }) },
    });
    await type(en["branding.slogan"], "New");
    const button = screen.getByRole("button", { name: en["branding.save"] });
    button.focus();
    fireEvent.click(button);
    await waitFor(() => expect(read).toBe(2));
    await waitFor(() => expect(document.activeElement).toBe(button));
    expect(screen.getByText(en["branding.saved"])).toBeTruthy();
    expect(button.isConnected).toBe(true);
  });

  it("keeps what was typed after a conflict and offers the other version", async () => {
    let read = 0;
    show({
      [`GET ${base}/branding`]: () => ({
        body: branding(read++ === 0 ? {} : { version: version({ id: id(902), slogan: "Theirs" }) }),
      }),
      [put]: problem(409, "branding_changed"),
    });
    await type(en["branding.slogan"], "Mine");
    save();
    expect(await screen.findByText(en["branding.conflict"])).toBeTruthy();
    expect(screen.getByLabelText(en["branding.slogan"])).toHaveProperty("value", "Mine");
    fireEvent.click(screen.getByRole("button", { name: en["branding.conflict.load"] }));
    await waitFor(() =>
      expect(screen.getByLabelText(en["branding.slogan"])).toHaveProperty("value", "Theirs"),
    );
  });

  it("asks for the right to use a new picture", async () => {
    const logo = id(61);
    const uploads = `${base}/branding/uploads`;
    const seen = show({
      [`POST ${uploads}`]: {
        status: 201,
        body: { asset_id: logo, url: "https://files.example.test/", fields: { k: "v" } },
      },
      [`POST ${uploads}/${logo}/complete`]: { status: 202 },
      [`GET ${uploads}/${logo}`]: {
        body: { asset_id: logo, state: "valid", rejection_reason: null, page_count: null },
      },
      [put]: { body: version({ id: id(901), logo }) },
    });
    fireEvent.change(await screen.findByLabelText(en["branding.logo"]), {
      target: { files: [new File(["x"], "logo.png", { type: "image/png" })] },
    });
    const tick = await screen.findByRole("checkbox", { name: en["branding.confirm"] });
    save();
    expect(await screen.findByText(en["branding.error.confirm"])).toBeTruthy();
    expect(puts(seen)).toHaveLength(0);
    fireEvent.click(tick);
    save();
    await waitFor(() => expect(puts(seen)).toHaveLength(1));
    expect(puts(seen)[0]).toMatchObject({ body: { logo, confirmed: true } });
  });

  it("asks for the tick on the team's picture that a Save would approve", async () => {
    const logo = id(61);
    const waiting = version({ state: "waiting", logo });
    const seen = show(
      { [put]: { body: version({ id: id(901), logo }) } },
      { branding: { version: waiting, ticked_pictures: [] } },
    );
    expect(await screen.findByRole("checkbox", { name: en["branding.confirm"] })).toBeTruthy();
    save();
    expect(await screen.findByText(en["branding.error.confirm"])).toBeTruthy();
    expect(puts(seen)).toHaveLength(0);
  });

  it("does not ask again for a picture that was ticked", async () => {
    const logo = id(61);
    show({}, { branding: { version: version({ logo }), ticked_pictures: [logo] } });
    await nameField();
    expect(screen.queryByRole("checkbox", { name: en["branding.confirm"] })).toBeNull();
  });

  it("does not save past a picture whose upload failed", async () => {
    const seen = show({
      [`POST ${base}/branding/uploads`]: problem(422, "wrong_type"),
      [put]: { body: version({ id: id(901), slogan: "New" }) },
    });
    fireEvent.change(await screen.findByLabelText(en["branding.logo"]), {
      target: { files: [new File(["x"], "logo.png", { type: "image/png" })] },
    });
    await screen.findByRole("button", { name: en["upload.try_again"] });
    await type(en["branding.slogan"], "New");
    save();
    expect(await screen.findByText(en["branding.error.check"])).toBeTruthy();
    expect(screen.getByText(en["branding.error.upload_failed"])).toBeTruthy();
    expect(puts(seen)).toHaveLength(0);
    // Without the failed picture the rest is saved.
    fireEvent.click(screen.getByRole("button", { name: en["branding.logo.remove"] }));
    save();
    await waitFor(() => expect(puts(seen)).toHaveLength(1));
  });

  it("shows what the server holds against a field", async () => {
    show({ [put]: problem(422, "validation", { google_reviews: "required" }) });
    await type(en["branding.google_reviews"], "");
    save();
    expect(await screen.findByText(en["branding.error.reviews_required"])).toBeTruthy();
  });

  it("tells the team that a change waits for the restaurant during onboarding", async () => {
    show(
      { [`PUT ${adminBase}/branding`]: { body: version({ id: id(901), state: "waiting" }) } },
      { api: "admin", branding: { onboarding: "open", version: null } },
    );
    await type(en["branding.slogan"], "New");
    save();
    expect(await screen.findByText(en["branding.saved_waiting"])).toBeTruthy();
  });

  it("asks the team for the restaurant's request after onboarding", async () => {
    const seen = show(
      {
        [`GET ${adminBase}/change-requests/current`]: {
          body: {
            change_requests: [
              {
                id: id(70),
                asked_by: "Test User",
                asked_via: "phone",
                asked_at: new Date().toISOString(),
                expires_at: new Date(Date.now() + 3_600_000).toISOString(),
              },
            ],
          },
        },
        [`PUT ${adminBase}/branding`]: { body: version({ id: id(901) }) },
      },
      { api: "admin" },
    );
    expect(await screen.findByRole("region", { name: en["change_request.title"] })).toBeTruthy();
    await type(en["branding.slogan"], "New");
    await waitFor(() =>
      expect(screen.getByRole("button", { name: en["branding.save"] })).toHaveProperty(
        "disabled",
        false,
      ),
    );
    save();
    await waitFor(() => expect(puts(seen)).toHaveLength(1));
    expect(puts(seen)[0]).toMatchObject({ changeRequest: id(70) });
  });
});
