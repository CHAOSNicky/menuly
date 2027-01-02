import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import {
  ME,
  OTHER,
  RID,
  TEAM_CAPS,
  assignees,
  detailRoutes,
  member,
  mount,
  setup,
  type Handler,
} from "./testkit";

setup();

const summary = (id: string, name: string, over: Record<string, unknown> = {}) => ({
  id,
  display_name: name,
  slug: name.toLowerCase().replace(/ /g, "-"),
  kind: "pilot",
  status: "onboarding",
  dashboard_access: "full",
  assigned_to: ME,
  created_at: "2026-01-01T00:00:00Z",
  ...over,
});

describe("restaurant list", () => {
  it("list defaults to assigned to me and filters by kind", async () => {
    const seen = mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "GET /api/admin/restaurants": {
          body: { restaurants: [summary(RID, "Cafe One")], next_cursor: null },
        },
      },
      "/restaurants",
    );
    const link = await screen.findByRole("link", { name: "Cafe One" });
    expect(link.getAttribute("href")).toBe(`/restaurants/${RID}`);
    const first = seen.find((s) => s.path === "/api/admin/restaurants");
    expect(first?.search).toContain("assignee=me");
    expect((screen.getByLabelText("Assigned to") as HTMLSelectElement).value).toBe("me");

    fireEvent.change(screen.getByLabelText("Kind"), { target: { value: "pilot" } });
    await waitFor(() =>
      expect(
        seen.some((s) => s.search.includes("kind=pilot") && s.search.includes("assignee=me")),
      ).toBe(true),
    );

    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: "all" } });
    await waitFor(() => {
      const last = seen.filter((s) => s.path === "/api/admin/restaurants").at(-1);
      expect(last?.search).not.toContain("assignee");
    });
  });

  it("list shows the empty and error states and loads the next page", async () => {
    let page = 0;
    const seen = mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "GET /api/admin/restaurants": () => {
          page += 1;
          if (page === 1) {
            return { body: { restaurants: [summary(RID, "Cafe One")], next_cursor: "CURSOR1" } };
          }
          return { body: { restaurants: [summary(OTHER, "Cafe Two")], next_cursor: null } };
        },
      },
      "/restaurants",
    );
    await screen.findByRole("link", { name: "Cafe One" });
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await screen.findByRole("link", { name: "Cafe Two" });
    expect(screen.getByRole("link", { name: "Cafe One" })).toBeDefined();
    expect(seen.at(-1)?.search).toContain("cursor=CURSOR1");
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("list says so when nothing matches", async () => {
    mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "GET /api/admin/restaurants": { body: { restaurants: [], next_cursor: null } },
      },
      "/restaurants",
    );
    expect(await screen.findByText("No restaurants match.")).toBeDefined();
  });

  it("list shows an error with a retry", async () => {
    mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "GET /api/admin/restaurants": problem(500, "internal"),
      },
      "/restaurants",
    );
    expect(await screen.findByText("The restaurants could not be loaded.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });
});

describe("create", () => {
  function fill(name: string, slug: string) {
    fireEvent.change(screen.getByLabelText("Display name"), { target: { value: name } });
    fireEvent.change(screen.getByLabelText("Slug"), { target: { value: slug } });
  }

  it("create shows slug field errors", async () => {
    const codes = ["slug_reserved", "slug_taken", "slug_invalid"];
    let n = 0;
    mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "POST /api/admin/restaurants": () => problem(422, "validation", { slug: codes[n++] ?? "" }),
      },
      "/restaurants/new",
    );
    await screen.findByRole("heading", { level: 1, name: "New restaurant" });
    fill("New Cafe", "New-Cafe ");
    fireEvent.click(screen.getByRole("button", { name: "Create restaurant" }));
    expect(await screen.findByText("This address is reserved.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Create restaurant" }));
    expect(
      await screen.findByText(
        "This address is or was used by a restaurant and can never be used again.",
      ),
    ).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Create restaurant" }));
    expect(
      await screen.findByText("Use 3 to 40 lower-case letters, digits and single hyphens."),
    ).toBeDefined();
  });

  it("create checks the name before sending", async () => {
    const seen = mount(TEAM_CAPS, { "GET /api/admin/assignees": assignees }, "/restaurants/new");
    await screen.findByRole("heading", { level: 1, name: "New restaurant" });
    fireEvent.click(screen.getByRole("button", { name: "Create restaurant" }));
    expect(await screen.findByText("Enter a name of up to 120 characters.")).toBeDefined();
    expect(seen.some((s) => s.method === "POST")).toBe(false);
  });

  it("create with and without an Owner", async () => {
    const bodies: unknown[] = [];
    mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "POST /api/admin/restaurants": (seen) => {
          bodies.push(seen.body);
          return { status: 201, body: { id: RID, slug: "new-cafe", version: 1 } };
        },
        ...detailRoutes({ display_name: "New Cafe", slug: "new-cafe" }),
      },
      "/restaurants/new",
    );
    await screen.findByRole("heading", { level: 1, name: "New restaurant" });
    expect(screen.queryByLabelText("Owner email")).toBeNull();
    fill("New Cafe", "new-cafe");
    fireEvent.change(screen.getByLabelText("Kind"), { target: { value: "demo" } });
    fireEvent.click(screen.getByRole("button", { name: "Create restaurant" }));
    expect(await screen.findByRole("heading", { level: 1, name: "New Cafe" })).toBeDefined();
    expect(bodies[0]).toEqual({ display_name: "New Cafe", slug: "new-cafe", kind: "demo" });
  });

  it("create with an Owner sends the invitation in the same request", async () => {
    const bodies: unknown[] = [];
    mount(
      TEAM_CAPS,
      {
        "GET /api/admin/assignees": assignees,
        "POST /api/admin/restaurants": (seen) => {
          bodies.push(seen.body);
          return problem(422, "validation", { owner_email: "invalid" });
        },
      },
      "/restaurants/new",
    );
    await screen.findByRole("heading", { level: 1, name: "New restaurant" });
    fill("New Cafe", "new-cafe");
    fireEvent.click(screen.getByLabelText("Invite the Owner now"));
    fireEvent.change(screen.getByLabelText("Owner email"), {
      target: { value: "owner@example.test" },
    });
    fireEvent.change(screen.getByLabelText("Owner name"), { target: { value: "Olive Owner" } });
    fireEvent.change(screen.getByLabelText("Language of the email"), { target: { value: "ta" } });
    await screen.findByRole("option", { name: "Test User" }); // the list loads after the form
    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: ME } });
    fireEvent.click(screen.getByRole("button", { name: "Create restaurant" }));
    expect(await screen.findByText("Enter a valid email address.")).toBeDefined();
    expect(bodies[0]).toEqual({
      display_name: "New Cafe",
      slug: "new-cafe",
      kind: "test",
      assigned_to: ME,
      owner: { email: "owner@example.test", full_name: "Olive Owner", ui_locale: "ta" },
    });
  });
});

describe("restaurant page", () => {
  it("display name is shown, not editable", async () => {
    mount(TEAM_CAPS, detailRoutes(), `/restaurants/${RID}`);
    expect(await screen.findByRole("heading", { level: 1, name: "Cafe Detail" })).toBeDefined();
    expect(screen.queryByLabelText("Display name")).toBeNull();
    expect(
      screen.getByRole("link", { name: "https://cafe-detail.menuly.localhost" }),
    ).toBeDefined();
    expect(screen.getByText("cafe-old")).toBeDefined();
  });

  it("links to the menu preview for everyone, to Branding only for who may prepare it", async () => {
    mount(TEAM_CAPS, detailRoutes(), `/restaurants/${RID}`);
    expect((await screen.findByRole("link", { name: "Menu preview" })).getAttribute("href")).toBe(
      `/restaurants/${RID}/preview`,
    );
    expect(screen.queryByRole("link", { name: "Branding" })).toBeNull();
    cleanup();

    mount([...TEAM_CAPS, "restaurants.branding.prepare"], detailRoutes(), `/restaurants/${RID}`);
    expect((await screen.findByRole("link", { name: "Branding" })).getAttribute("href")).toBe(
      `/restaurants/${RID}/branding`,
    );
  });

  it("slug change needs confirmation naming both hosts", async () => {
    const seen = mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`POST /api/admin/restaurants/${RID}/slug`]: { body: { slug: "cafe-new", version: 5 } },
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("New slug"), { target: { value: " Cafe-New " } });
    fireEvent.click(screen.getByRole("button", { name: "Change slug" }));
    const confirm = await screen.findByRole("alertdialog", { name: "Change the slug?" });
    expect(confirm.textContent).toContain("https://cafe-detail.menuly.localhost");
    expect(confirm.textContent).toContain("https://cafe-new.menuly.localhost");
    expect(confirm.textContent).toContain("forever");
    expect(seen.some((s) => s.method === "POST")).toBe(false);

    fireEvent.click(within(confirm).getByRole("button", { name: "Yes, change the slug" }));
    await waitFor(() => expect(seen.some((s) => s.path.endsWith("/slug"))).toBe(true));
    expect(seen.find((s) => s.path.endsWith("/slug"))?.body).toEqual({
      slug: "cafe-new",
      version: 4,
    });
    expect(await screen.findByText("The slug is changed.")).toBeDefined();
  });

  it("slug change cancelled sends nothing", async () => {
    const seen = mount(TEAM_CAPS, detailRoutes(), `/restaurants/${RID}`);
    fireEvent.change(await screen.findByLabelText("New slug"), { target: { value: "cafe-new" } });
    fireEvent.click(screen.getByRole("button", { name: "Change slug" }));
    const confirm = await screen.findByRole("alertdialog", { name: "Change the slug?" });
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(seen.some((s) => s.method === "POST")).toBe(false);
  });

  it("slug change shows the field error", async () => {
    mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`POST /api/admin/restaurants/${RID}/slug`]: problem(422, "validation", {
          slug: "slug_taken",
        }),
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("New slug"), { target: { value: "cafe-old" } });
    fireEvent.click(screen.getByRole("button", { name: "Change slug" }));
    fireEvent.click(await screen.findByRole("button", { name: "Yes, change the slug" }));
    expect(
      await screen.findByText(
        "This address is or was used by a restaurant and can never be used again.",
      ),
    ).toBeDefined();
  });

  it("version conflict shows reload guidance", async () => {
    mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`POST /api/admin/restaurants/${RID}/slug`]: problem(409, "version_conflict"),
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("New slug"), { target: { value: "cafe-new" } });
    fireEvent.click(screen.getByRole("button", { name: "Change slug" }));
    fireEvent.click(await screen.findByRole("button", { name: "Yes, change the slug" }));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("changed by someone else");
  });

  it("kind and assignee are saved with the version", async () => {
    const seen = mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`PATCH /api/admin/restaurants/${RID}`]: { body: { id: RID, version: 5 } },
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("Kind"), { target: { value: "demo" } });
    await screen.findByRole("option", { name: "Other Admin" }); // the list loads after the form
    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: OTHER } });
    fireEvent.click(screen.getByRole("button", { name: "Save details" }));
    expect(await screen.findByText("Details saved.")).toBeDefined();
    expect(seen.find((s) => s.method === "PATCH")?.body).toEqual({
      kind: "demo",
      assigned_to: OTHER,
      version: 4,
    });
  });

  it("after a version conflict the form shows the new values and does not undo them", async () => {
    let reads = 0;
    const seen = mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        // Someone else changed the kind to demo (version 5) meanwhile.
        [`GET /api/admin/restaurants/${RID}`]: () => {
          reads += 1;
          const changed = reads > 1 ? { kind: "demo", version: 5 } : {};
          return detailRoutes(changed)[`GET /api/admin/restaurants/${RID}`] ?? { status: 500 };
        },
        [`PATCH /api/admin/restaurants/${RID}`]: problem(409, "version_conflict"),
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("Kind"), { target: { value: "test" } });
    fireEvent.click(screen.getByRole("button", { name: "Save details" }));
    expect((await screen.findByRole("alert")).textContent).toContain("changed by someone else");
    await waitFor(() =>
      expect((screen.getByLabelText("Kind") as HTMLSelectElement).value).toBe("demo"),
    );
    expect((screen.getByLabelText("Assigned to") as HTMLSelectElement).value).toBe("");
    // Saving again sends nothing: the form holds no edit of its own.
    fireEvent.click(screen.getByRole("button", { name: "Save details" }));
    expect(seen.filter((s) => s.method === "PATCH").length).toBe(1);
  });

  it("without restaurants.create the details and the slug are read-only", async () => {
    mount(
      ["restaurants.access_all"],
      detailRoutes({}, [member(OTHER, "Olive Owner", "owner", "active")]),
      `/restaurants/${RID}`,
    );
    await screen.findByRole("heading", { level: 1, name: "Cafe Detail" });
    expect(screen.queryByRole("button", { name: "Save details" })).toBeNull();
    expect(screen.queryByLabelText("New slug")).toBeNull();
    expect(screen.queryByRole("button", { name: "Send invitation" })).toBeNull();
  });

  it("the page shows an error when the restaurant cannot be read", async () => {
    mount(
      TEAM_CAPS,
      { [`GET /api/admin/restaurants/${RID}`]: problem(404, "not_found") },
      `/restaurants/${RID}`,
    );
    expect(await screen.findByText("This restaurant could not be loaded.")).toBeDefined();
  });
});

describe("owner section", () => {
  it("Owner section offers Invite, then Send again, none with an active Owner", async () => {
    // No Owner: invite.
    const seen = mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`POST /api/admin/restaurants/${RID}/owner-invitation`]: {
          status: 201,
          body: {
            membership_id: "m-x",
            user_id: OTHER,
            invitation_id: "i-x",
            expires_at: "2026-12-30T00:00:00Z",
          },
        },
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("Owner's email"), {
      target: { value: "owner@example.test" },
    });
    fireEvent.change(screen.getByLabelText("Owner's name"), { target: { value: "Olive Owner" } });
    // The members panel below has a picker of its own.
    const form = screen.getByLabelText("Owner's email").closest("form") as HTMLElement;
    fireEvent.change(within(form).getByLabelText("Language of the email"), {
      target: { value: "kn" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Invite Owner" }));
    expect(await screen.findByText("Invitation sent. The link works for 7 days.")).toBeDefined();
    expect(seen.find((s) => s.path.endsWith("/owner-invitation"))?.body).toEqual({
      email: "owner@example.test",
      full_name: "Olive Owner",
      ui_locale: "kn",
    });
  });

  it("Owner section offers Send again while an invitation is pending", async () => {
    const seen = mount(
      TEAM_CAPS,
      {
        ...detailRoutes({}, [member(OTHER, "Olive Owner", "owner", "invited")]),
        [`POST /api/admin/restaurants/${RID}/owner-invitation`]: {
          status: 201,
          body: {
            membership_id: "m-x",
            user_id: OTHER,
            invitation_id: "i-y",
            expires_at: "2026-12-30T00:00:00Z",
          },
        },
      },
      `/restaurants/${RID}`,
    );
    expect(await screen.findByText(/invitation is pending/)).toBeDefined();
    expect(screen.queryByRole("button", { name: "Invite Owner" })).toBeNull();
    expect(((await screen.findByLabelText("Owner's email")) as HTMLInputElement).value).toBe(
      "olive.owner@example.test",
    );
    fireEvent.click(screen.getByRole("button", { name: "Send again" }));
    expect(await screen.findByText("Invitation sent. The link works for 7 days.")).toBeDefined();
    expect(seen.find((s) => s.path.endsWith("/owner-invitation"))?.body).toEqual({
      email: "olive.owner@example.test",
      full_name: "Olive Owner",
      ui_locale: "en",
    });
  });

  it("Owner section offers nothing with an active Owner", async () => {
    mount(
      TEAM_CAPS,
      detailRoutes({}, [member(OTHER, "Olive Owner", "owner", "active", 3)]),
      `/restaurants/${RID}`,
    );
    expect(await screen.findByText("Owner: Olive Owner")).toBeDefined();
    expect(screen.queryByLabelText("Owner's email")).toBeNull();
    expect(screen.queryByRole("button", { name: "Send again" })).toBeNull();
    // The transfer form is the members panel's.
    expect(await screen.findByRole("button", { name: "Transfer ownership" })).toBeDefined();
  });

  it("an owner_exists answer shows its message", async () => {
    mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`POST /api/admin/restaurants/${RID}/owner-invitation`]: problem(409, "owner_exists"),
      },
      `/restaurants/${RID}`,
    );
    fireEvent.change(await screen.findByLabelText("Owner's email"), {
      target: { value: "owner@example.test" },
    });
    fireEvent.change(screen.getByLabelText("Owner's name"), { target: { value: "Olive Owner" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite Owner" }));
    expect(await screen.findByText("This restaurant already has an Owner.")).toBeDefined();
  });
});

// The menu screens of the team (T7): the menu editor needs restaurants.draft.edit; the quick
// screen and the settings need only restaurants.access_all.
const dosa = "00000000-0000-0000-0000-000000000021";
const breakfast = "00000000-0000-0000-0000-000000000011";
const menuBody = {
  settings: {
    tax_display: "not_specified",
    unavailable_default: "hide",
    search_indexable: true,
    version: 1,
  },
  categories: [
    {
      id: breakfast,
      name: "Breakfast",
      sort_order: 0,
      visibility: "visible",
      version: 1,
      items: [
        {
          id: dosa,
          category_id: breakfast,
          price_mode: "listed",
          prices: [
            {
              id: "00000000-0000-0000-0000-000000000301",
              label_code: null,
              label_custom: null,
              amount_paise: 6000,
            },
          ],
          availability: "available",
          unavailable_display: null,
          visibility: "visible",
          version: 1,
          name: "Masala Dosa",
          draft: null,
        },
      ],
    },
  ],
};
const SUPPORT_CAPS = [
  "restaurants.access_all",
  "restaurants.price.update",
  "restaurants.availability.update",
];
const ADMIN_MENU_CAPS = [
  ...TEAM_CAPS,
  "restaurants.draft.edit",
  "restaurants.price.update",
  "restaurants.availability.update",
  "restaurants.unavailable_rule.update",
  "restaurants.visibility.update",
  "restaurants.tax_display.update",
];
const withMenu = () => ({
  ...detailRoutes(),
  [`GET /api/admin/restaurants/${RID}/menu`]: { body: menuBody },
});

describe("menu routes", () => {
  it("admin restaurant page links to the menu", async () => {
    mount(ADMIN_MENU_CAPS, withMenu(), `/restaurants/${RID}`);
    await screen.findByRole("heading", { level: 1, name: "Cafe Detail" });
    expect(screen.getByRole("link", { name: "Edit the menu" }).getAttribute("href")).toBe(
      `/restaurants/${RID}/menu`,
    );
    expect(
      screen.getByRole("link", { name: "Update availability and prices" }).getAttribute("href"),
    ).toBe(`/restaurants/${RID}/quick`);
    expect(screen.getByRole("link", { name: "Menu settings" }).getAttribute("href")).toBe(
      `/restaurants/${RID}/menu/settings`,
    );
  });

  it("admin restaurant page links to the photos beside the menu", async () => {
    const caps = [
      ...ADMIN_MENU_CAPS,
      "restaurants.photos.upload",
      "restaurants.photos.rights_record",
    ];
    mount(caps, withMenu(), `/restaurants/${RID}`);
    expect((await screen.findByRole("link", { name: "Photos" })).getAttribute("href")).toBe(
      `/restaurants/${RID}/photos`,
    );
    cleanup();
    mount(caps, withMenu(), `/restaurants/${RID}/photos`);
    expect(await screen.findByRole("button", { name: "Add photos" })).toBeDefined();
    cleanup();
    mount(ADMIN_MENU_CAPS, withMenu(), `/restaurants/${RID}`);
    await screen.findByRole("heading", { level: 1, name: "Cafe Detail" });
    expect(screen.queryByRole("link", { name: "Photos" })).toBeNull();
  });

  it("admin routes open the menu, item, quick and settings screens", async () => {
    mount(ADMIN_MENU_CAPS, withMenu(), `/restaurants/${RID}/menu`);
    expect((await screen.findByRole("link", { name: "Masala Dosa" })).getAttribute("href")).toBe(
      `/restaurants/${RID}/menu/items/${dosa}`,
    );
    cleanup();
    mount(ADMIN_MENU_CAPS, withMenu(), `/restaurants/${RID}/menu/items/new?category=${breakfast}`);
    expect(await screen.findByRole("heading", { name: "New item" })).toBeDefined();
    cleanup();
    mount(ADMIN_MENU_CAPS, withMenu(), `/restaurants/${RID}/quick`);
    expect(await screen.findByRole("switch", { name: "Available: Masala Dosa" })).toBeDefined();
    cleanup();
    mount(ADMIN_MENU_CAPS, withMenu(), `/restaurants/${RID}/menu/settings`);
    expect(await screen.findByRole("radio", { name: "Prices include tax" })).toBeDefined();
  });

  it("Support reaches the quick screen but not the menu editor controls", async () => {
    mount(SUPPORT_CAPS, withMenu(), `/restaurants/${RID}/quick`);
    expect(await screen.findByRole("switch", { name: "Available: Masala Dosa" })).toBeDefined();
    expect(screen.queryByRole("button", { name: /^Hide / })).toBeNull();
    cleanup();
    mount(SUPPORT_CAPS, withMenu(), `/restaurants/${RID}/menu`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    cleanup();
    mount(SUPPORT_CAPS, withMenu(), `/restaurants/${RID}`);
    await screen.findByRole("heading", { level: 1, name: "Cafe Detail" });
    expect(screen.getByRole("link", { name: "Update availability and prices" })).toBeDefined();
    expect(screen.queryByRole("link", { name: "Edit the menu" })).toBeNull();
  });
});

describe("creating an item as the team", () => {
  it("returns to the menu after the item is created", async () => {
    const seen = mount(
      ADMIN_MENU_CAPS,
      {
        ...withMenu(),
        [`POST /api/admin/restaurants/${RID}/items`]: {
          status: 201,
          body: menuBody.categories[0]?.items[0],
        },
      },
      `/restaurants/${RID}/menu/items/new?category=${breakfast}`,
    );
    fireEvent.change(await screen.findByLabelText("Name"), { target: { value: "Idli" } });
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "40" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create item" }));
    expect(await screen.findByRole("link", { name: "Masala Dosa" })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Create item" })).toBeNull();
    expect(seen.filter((r) => r.method === "POST")).toHaveLength(1);
  });
});

describe("tables of a restaurant", () => {
  const table = "00000000-0000-0000-0000-00000000007a";
  const admin = `/api/admin/restaurants/${RID}`;

  it("a change by the team after onboarding names the restaurant's request", async () => {
    const seen = mount(
      [...TEAM_CAPS, "restaurants.tables.manage"],
      {
        ...detailRoutes(),
        [`GET ${admin}/menu`]: { body: { onboarding: "ended" } },
        [`GET ${admin}/change-requests/current`]: {
          body: {
            change_requests: [
              { id: "request-1", asked_by: "Test Owner", expires_at: "2099-01-01T00:00:00Z" },
            ],
          },
        },
        [`GET ${admin}/tables`]: {
          body: { tables: [{ id: table, label: "Table 4", url: "https://menuly.test/q/abc" }] },
        },
        [`GET ${admin}/ordering-settings`]: {
          body: {
            ordering_on: false,
            order_route: "staff_first",
            cancel_rule: "staff",
            tax_display_set: true,
          },
        },
        [`DELETE ${admin}/tables/${table}`]: { status: 204 },
      },
      `/restaurants/${RID}`,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Remove Table 4" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, remove Table 4" }));
    await waitFor(() => expect(seen.some((s) => s.method === "DELETE")).toBe(true));
    expect(seen.find((s) => s.method === "DELETE")?.changeRequest).toBe("request-1");
    // The cancel setting is the Owner's after onboarding.
    expect(screen.queryByRole("button", { name: "Save cancel setting" })).toBeNull();
  });
});

describe("contact details of a restaurant that is past onboarding", () => {
  const admin = `/api/admin/restaurants/${RID}`;
  const after = (current: unknown[], extra: Record<string, Handler>) =>
    mount(
      TEAM_CAPS,
      {
        ...detailRoutes(),
        [`GET ${admin}/menu`]: { body: { onboarding: "ended" } },
        [`GET ${admin}/change-requests/current`]: { body: { change_requests: current } },
        ...extra,
      },
      `/restaurants/${RID}`,
    );
  const request = { id: "request-1", asked_by: "Test Owner", expires_at: "2099-01-01T00:00:00Z" };

  // A form shown before this is known would unlock in front of the reader.
  it("shows the form once it is known where onboarding stands", async () => {
    let answer: ((reply: { body: unknown }) => void) | undefined;
    after([], {
      [`GET ${admin}/menu`]: () =>
        new Promise((resolve) => {
          answer = resolve;
        }),
    });
    await screen.findByRole("heading", { name: en["contacts.title"] });
    const save = () => screen.findByRole("button", { name: en["contacts.save"] }, { timeout: 300 });
    await expect(save()).rejects.toThrow();
    act(() => answer?.({ body: { onboarding: "open" } }));
    expect(await save()).toHaveProperty("disabled", false);
  });

  it("saves on the restaurant's recorded request, which it names", async () => {
    const seen = after([request], { [`PUT ${admin}/profile`]: { body: { version: 1 } } });
    const save = await screen.findByRole("button", { name: en["contacts.save"] });
    await waitFor(() => expect(save).toHaveProperty("disabled", false));
    fireEvent.click(save);
    expect(await screen.findByText(en["contacts.saved"])).toBeDefined();
    expect(seen.find((s) => s.method === "PUT")?.changeRequest).toBe("request-1");
  });

  it("holds Save until a request is recorded", async () => {
    after([], {});
    expect(await screen.findByText(en["change_request.locked"])).toBeDefined();
    const save = await screen.findByRole("button", { name: en["contacts.save"] });
    expect(save).toHaveProperty("disabled", true);
  });

  it("says why when the request cannot be used", async () => {
    after([request], {
      [`PUT ${admin}/profile`]: { status: 409, body: { code: "change_request_invalid" } },
    });
    const save = await screen.findByRole("button", { name: en["contacts.save"] });
    await waitFor(() => expect(save).toHaveProperty("disabled", false));
    fireEvent.click(save);
    expect(await screen.findByText(en["change_request.invalid"])).toBeDefined();
  });
});
