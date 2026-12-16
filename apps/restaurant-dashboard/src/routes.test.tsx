import { cleanup, configure, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { membership, restA, restB, sessionOf } from "@menuly/dashboard-shell/testing";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { routes } from "./routes";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

const restC = "00000000-0000-0000-0000-0000000000c3";
const OWNER_CAPS = ["dashboard.view", "members.manage", "profile.contacts.edit"];
const STAFF_CAPS = ["dashboard.view"];

function restaurantBody(rid: string, name: string, over: Record<string, unknown> = {}) {
  const slug = name.toLowerCase().replace(/ /g, "-");
  return {
    id: rid,
    display_name: name,
    slug,
    status: "active",
    dashboard_access: "full",
    public_url: `https://${slug}.menuly.localhost`,
    ...over,
  };
}

const profile = {
  phone: "+919876543210",
  whatsapp: null,
  email: null,
  address_line1: null,
  address_line2: null,
  locality: null,
  city: "Bengaluru",
  pincode: null,
  maps_url: null,
  version: 3,
};

function mount(
  session: Reply | (() => Reply),
  extra: Record<string, Reply | (() => Reply)>,
  path: string,
) {
  const { client, seen } = scripted({ "GET /api/auth/session": session, ...extra });
  renderAt(<DashboardApp app="restaurant" routes={routes} client={client} />, path);
  return seen;
}

describe("restaurant start page", () => {
  it("single membership opens its restaurant", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      "/",
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Cafe A" })).toBeDefined();
  });

  it("several memberships show the picker", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [
          membership(restA, "Cafe A", OWNER_CAPS),
          membership(restB, "Cafe B", STAFF_CAPS),
        ],
      }),
      {},
      "/",
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: "Choose a restaurant" }),
    ).toBeDefined();
    expect(screen.getByRole("link", { name: "Cafe A" }).getAttribute("href")).toBe(`/r/${restA}`);
    expect(screen.getByRole("link", { name: "Cafe B" }).getAttribute("href")).toBe(`/r/${restB}`);
  });

  it("no membership shows the empty state", async () => {
    mount(sessionOf({ kind: "restaurant", memberships: [] }), {}, "/");
    expect(
      await screen.findByRole("heading", { level: 1, name: "No restaurant yet" }),
    ).toBeDefined();
    expect(screen.queryByRole("link", { name: "Cafe A" })).toBeNull();
  });

  it("shell returns to the picker on 404", async () => {
    // The first session lists two restaurants; Cafe A is closed to the user by the
    // time its page loads, and the session read again no longer lists it.
    let reads = 0;
    mount(
      () => {
        reads += 1;
        return sessionOf({
          kind: "restaurant",
          memberships:
            reads === 1
              ? [membership(restA, "Cafe A", OWNER_CAPS), membership(restB, "Cafe B", STAFF_CAPS)]
              : [membership(restB, "Cafe B", STAFF_CAPS), membership(restC, "Cafe C", OWNER_CAPS)],
        });
      },
      { [`GET /api/restaurants/${restA}`]: problem(404, "not_found") },
      `/r/${restA}`,
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: "Choose a restaurant" }),
    ).toBeDefined();
    expect(screen.getByRole("status").textContent).toContain("no longer have access");
    expect(screen.queryByRole("link", { name: "Cafe A" })).toBeNull();
    expect(screen.getByRole("link", { name: "Cafe C" })).toBeDefined();
  });

  it("a single remaining membership is not opened again after a 404", async () => {
    let reads = 0;
    mount(
      () => {
        reads += 1;
        return sessionOf({
          kind: "restaurant",
          memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
        });
      },
      { [`GET /api/restaurants/${restA}`]: problem(404, "not_found") },
      `/r/${restA}`,
    );
    // The stale session still lists Cafe A; the page shows the notice and a link, no loop.
    expect(await screen.findByText(/no longer have access/)).toBeDefined();
    await waitFor(() => expect(reads).toBeGreaterThan(1));
    expect(screen.getByRole("link", { name: "Cafe A" })).toBeDefined();
  });
});

describe("restaurant home", () => {
  it("restaurant home links to /totp/enrol for a user without a factor", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        totpEnrolled: false,
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      `/r/${restA}`,
    );
    const link = await screen.findByRole("link", { name: "Set up two-step verification" });
    expect(link.getAttribute("href")).toBe("/totp/enrol");
  });

  it("home shows the public address and the status", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        totpEnrolled: true,
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: {
          body: restaurantBody(restA, "Cafe A", { status: "onboarding" }),
        },
      },
      `/r/${restA}`,
    );
    const address = await screen.findByRole("link", { name: "https://cafe-a.menuly.localhost" });
    expect(address.getAttribute("href")).toBe("https://cafe-a.menuly.localhost");
    expect(screen.getByText("Being set up")).toBeDefined();
    expect(screen.queryByRole("link", { name: "Set up two-step verification" })).toBeNull();
  });

  it("home says so when the dashboard is read-only", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: {
          body: restaurantBody(restA, "Cafe A", { dashboard_access: "read_only" }),
        },
      },
      `/r/${restA}`,
    );
    expect(await screen.findByText(/read-only/)).toBeDefined();
  });

  it("home shows an error with a retry when the restaurant cannot be read", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: problem(500, "internal") },
      `/r/${restA}`,
    );
    expect(await screen.findByRole("alert")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });
});

describe("navigation by role", () => {
  it("Staff sees no Members link", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", STAFF_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      `/r/${restA}`,
    );
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    await screen.findByRole("heading", { level: 1, name: "Cafe A" });
    expect(nav.querySelector("a[href$='/members']")).toBeNull();
    expect(nav.querySelector("a[href$='/contacts']")).not.toBeNull();
  });

  it("the Owner sees the Members link", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      { [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") } },
      `/r/${restA}`,
    );
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    expect(nav.querySelector(`a[href='/r/${restA}/members']`)).not.toBeNull();
  });
});

describe("contacts", () => {
  it("Staff sees contacts read-only", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", STAFF_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/profile`]: { body: profile },
      },
      `/r/${restA}/contacts`,
    );
    expect(await screen.findByText("+91 98765 43210")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    expect(screen.queryByLabelText("Phone")).toBeNull();
  });

  it("the Owner edits contacts", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/profile`]: { body: profile },
      },
      `/r/${restA}/contacts`,
    );
    expect(await screen.findByRole("button", { name: "Save" })).toBeDefined();
    expect(((await screen.findByLabelText("Phone")) as HTMLInputElement).value).toBe("9876543210");
  });

  it("a read-only restaurant shows contacts without a form even to the Owner", async () => {
    mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: {
          body: restaurantBody(restA, "Cafe A", { dashboard_access: "read_only" }),
        },
        [`GET /api/restaurants/${restA}/profile`]: { body: profile },
      },
      `/r/${restA}/contacts`,
    );
    expect(await screen.findByText("+91 98765 43210")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });
});

describe("members route", () => {
  it("lists the members through the restaurant endpoints", async () => {
    const seen = mount(
      sessionOf({
        kind: "restaurant",
        memberships: [membership(restA, "Cafe A", OWNER_CAPS)],
      }),
      {
        [`GET /api/restaurants/${restA}`]: { body: restaurantBody(restA, "Cafe A") },
        [`GET /api/restaurants/${restA}/members`]: { body: { members: [] } },
      },
      `/r/${restA}/members`,
    );
    expect(await screen.findByText("There are no members yet.")).toBeDefined();
    expect(seen.some((s) => s.path === `/api/restaurants/${restA}/members`)).toBe(true);
  });
});
