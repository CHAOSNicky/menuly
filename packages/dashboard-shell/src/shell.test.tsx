import { cleanup, configure, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { DashboardApp } from "./DashboardApp";
import { Home } from "./Home";
import type { ShellRoute } from "./routes";
import { membership, page, restA, restB, sessionOf } from "./testkit";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

const raw = import.meta.glob("../../../apps/*/src/*.{ts,tsx}", {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

describe("one shell for both apps", () => {
  it("one main for both apps", () => {
    const files = Object.keys(raw);
    for (const app of ["admin-dashboard", "restaurant-dashboard"]) {
      const names = files
        .filter((f) => f.includes(`/apps/${app}/src/`))
        .map((f) => f.split("/").pop());
      expect(names).toContain("main.tsx");
      expect(names).toContain("routes.tsx");
      // No app has its own App or Home: both are shared (doc 06 T6).
      expect(names).not.toContain("App.tsx");
      expect(names).not.toContain("Home.tsx");
      const main = raw[files.find((f) => f.endsWith(`/apps/${app}/src/main.tsx`)) ?? ""] ?? "";
      expect(main).toContain("startDashboard(");
      expect(main).not.toContain("createRoot");
      expect(main).not.toContain("BrowserRouter");
      expect(main).not.toContain("AuthGate");
    }
  });
});

const routes: ShellRoute[] = [
  { path: "/", element: page("start page") },
  { path: "/open", element: page("open page"), navKey: "shell.account.name" },
  {
    path: "/team",
    element: page("team page"),
    navKey: "members.title",
    capability: "internal.users.manage",
    scope: "internal",
  },
  {
    path: "/restaurants",
    element: page("restaurants page"),
    navKey: "members.role.owner",
    capability: "restaurants.access_all",
    scope: "internal",
  },
  {
    path: "/r/:rid/members",
    element: page("members page"),
    navKey: "members.col.role",
    capability: "members.manage",
    scope: "restaurant",
  },
];

function app(kind: "restaurant" | "internal", session: ReturnType<typeof sessionOf>) {
  const { client } = scripted({ "GET /api/auth/session": session });
  return (
    <DashboardApp
      app={kind === "internal" ? "admin" : "restaurant"}
      routes={routes}
      client={client}
    />
  );
}

describe("navigation", () => {
  it("nav hides a route without its capability", async () => {
    renderAt(
      app(
        "internal",
        sessionOf({ kind: "internal", internalCapabilities: ["restaurants.access_all"] }),
      ),
      "/",
    );
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    expect(nav.textContent).toContain("Name"); // /open has no capability
    expect(nav.textContent).toContain("Owner"); // /restaurants: held
    expect(nav.textContent).not.toContain("Members"); // /team: not held
    // A restaurant-scoped route is not offered where no restaurant is open.
    expect(nav.textContent).not.toContain("Role");
    expect(screen.getByText("start page")).toBeDefined();
  });

  it("nav checks a restaurant route against the open restaurant's capabilities", async () => {
    const session = sessionOf({
      kind: "restaurant",
      memberships: [
        membership(restA, "Cafe A", ["members.manage", "dashboard.view"]),
        membership(restB, "Cafe B", ["dashboard.view"]),
      ],
    });
    renderAt(app("restaurant", session), `/r/${restA}/members`);
    const nav = await screen.findByRole("navigation", { name: "Main navigation" });
    const link = nav.querySelector("a[href$='/members']");
    expect(link?.getAttribute("href")).toBe(`/r/${restA}/members`);
    expect(screen.getByText("Restaurant: Cafe A")).toBeDefined();
    cleanup();

    renderAt(app("restaurant", session), `/r/${restB}/members`);
    const nav2 = await screen.findByRole("navigation", { name: "Main navigation" });
    expect(nav2.querySelector("a[href$='/members']")).toBeNull();
    expect(screen.getByText("Restaurant: Cafe B")).toBeDefined();
  });

  it("a page without its capability shows the forbidden page, not the screen", async () => {
    renderAt(
      app(
        "internal",
        sessionOf({ kind: "internal", internalCapabilities: ["restaurants.access_all"] }),
      ),
      "/team",
    );
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "You are not allowed to open this page",
      }),
    ).toBeDefined();
    expect(screen.queryByText("team page")).toBeNull();
    cleanup();

    renderAt(
      app(
        "internal",
        sessionOf({ kind: "internal", internalCapabilities: ["internal.users.manage"] }),
      ),
      "/team",
    );
    expect(await screen.findByText("team page")).toBeDefined();
    cleanup();

    // A restaurant route is checked against the restaurant in the path.
    const session = sessionOf({
      kind: "restaurant",
      memberships: [
        membership(restA, "Cafe A", ["members.manage"]),
        membership(restB, "Cafe B", []),
      ],
    });
    renderAt(app("restaurant", session), `/r/${restB}/members`);
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "You are not allowed to open this page",
      }),
    ).toBeDefined();
    cleanup();
    renderAt(app("restaurant", session), `/r/${restA}/members`);
    expect(await screen.findByText("members page")).toBeDefined();
  });

  it("no navigation landmark is rendered when the page lists no links", async () => {
    // The route table has no route with a navigation entry.
    const { client } = scripted({ "GET /api/auth/session": sessionOf({ kind: "restaurant" }) });
    renderAt(
      <DashboardApp
        app="restaurant"
        routes={[{ path: "/", element: page("start page") }]}
        client={client}
      />,
      "/account",
    );
    await screen.findByRole("heading", { level: 1, name: "Your account" });
    expect(screen.queryByRole("navigation")).toBeNull();
  });

  it("an unknown path shows the not-found page", async () => {
    renderAt(app("restaurant", sessionOf({ kind: "restaurant" })), "/nowhere");
    expect(await screen.findByRole("heading", { level: 1, name: "Page not found" })).toBeDefined();
  });

  it("a signed-out visitor is sent to the login screen, not the shell", async () => {
    const { client } = scripted({ "GET /api/auth/session": problem(401, "unauthenticated") });
    renderAt(<DashboardApp app="admin" routes={routes} client={client} />, "/");
    expect(await screen.findByLabelText("Email")).toBeDefined();
    expect(screen.queryByRole("navigation", { name: "Main navigation" })).toBeNull();
  });
});

describe("account", () => {
  it("account menu links to /totp/enrol only for a restaurant user without a factor", async () => {
    renderAt(app("restaurant", sessionOf({ kind: "restaurant", totpEnrolled: false })), "/account");
    const link = await screen.findByRole("link", { name: "Set up two-step verification" });
    expect(link.getAttribute("href")).toBe("/totp/enrol");
    cleanup();

    renderAt(app("restaurant", sessionOf({ kind: "restaurant", totpEnrolled: true })), "/account");
    await screen.findByRole("heading", { level: 1, name: "Your account" });
    expect(screen.queryByRole("link", { name: "Set up two-step verification" })).toBeNull();
    expect(screen.getByText("Two-step verification is on.")).toBeDefined();
    cleanup();

    // Internal users enrol at login (D-50); the account screen never offers it.
    renderAt(app("internal", sessionOf({ kind: "internal", totpEnrolled: true })), "/account");
    await screen.findByRole("heading", { level: 1, name: "Your account" });
    expect(screen.queryByRole("link", { name: "Set up two-step verification" })).toBeNull();
  });

  it("the shared Home links to /totp/enrol for a restaurant user without a factor", async () => {
    const withHome: ShellRoute[] = [{ path: "/", element: <Home /> }];
    const { client } = scripted({
      "GET /api/auth/session": sessionOf({ kind: "restaurant", totpEnrolled: false }),
    });
    renderAt(<DashboardApp app="restaurant" routes={withHome} client={client} />, "/");
    expect(await screen.findByRole("link", { name: "Set up two-step verification" })).toBeDefined();
  });
});

const owner = ["members.manage", "dashboard.view"];
const grouped: ShellRoute[] = [
  { path: "/r/:rid/bare", element: page("bare page"), bare: true },
  { path: "/", element: page("start page") },
  { path: "/r/:rid", element: page("home page"), navKey: "shell.account.name", icon: "home" },
  {
    path: "/r/:rid/members",
    element: page("members page"),
    navKey: "members.title",
    navGroup: "more",
    capability: "members.manage",
  },
];

function frame(memberships: ReturnType<typeof membership>[], path = `/r/${restA}`) {
  const { client } = scripted({
    "GET /api/auth/session": sessionOf({ kind: "restaurant", memberships }),
  });
  renderAt(<DashboardApp app="restaurant" routes={grouped} client={client} />, path);
}

const menuButton = () => screen.findByRole("button", { name: en["shell.menu"] });
const open = (button: HTMLElement) => button.getAttribute("aria-expanded");

describe("the frame", () => {
  it("shows the logo, the main entries and the rest under More", async () => {
    frame([membership(restA, "Cafe A", owner)]);
    const nav = await screen.findByRole("navigation", { name: en["shell.nav.label"] });
    const more = within(nav).getByRole("list", { name: en["shell.more"] });
    expect(within(more).getByRole("link", { name: en["members.title"] })).toBeDefined();
    expect(within(more).queryByRole("link", { name: en["shell.account.name"] })).toBeNull();
    const home = within(nav).getByRole("link", { name: en["shell.account.name"] });
    expect(home.getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: "Menuly" })).toBeDefined();
  });

  it("a bare page has no navigation", async () => {
    frame([membership(restA, "Cafe A", owner)], `/r/${restA}/bare`);
    expect(await screen.findByText("bare page")).toBeDefined();
    expect(screen.queryByRole("navigation")).toBeNull();
    expect(screen.queryByRole("banner")).toBeNull();
    expect(screen.getByRole("main").textContent).toContain("bare page");
    expect(screen.getByRole("link", { name: en["shell.skip"] })).toBeDefined();
  });

  it("opens from the Menu button and closes on Escape, returning the focus", async () => {
    frame([membership(restA, "Cafe A", owner)]);
    const button = await menuButton();
    expect(open(button)).toBe("false");
    fireEvent.click(button);
    expect(open(button)).toBe("true");
    fireEvent.keyDown(screen.getByRole("link", { name: en["members.title"] }), { key: "Escape" });
    expect(open(button)).toBe("false");
    expect(document.activeElement).toBe(button);
  });

  it("closes after a choice", async () => {
    frame([membership(restA, "Cafe A", owner)]);
    const button = await menuButton();
    fireEvent.click(button);
    fireEvent.click(screen.getByRole("link", { name: en["members.title"] }));
    expect(await screen.findByText("members page")).toBeDefined();
    expect(open(button)).toBe("false");
    expect(document.activeElement).toBe(button);
  });

  it("leaves the switcher off the start page, which already lists the restaurants", async () => {
    frame([membership(restA, "Cafe A", owner), membership(restB, "Cafe B", owner)], "/");
    await screen.findByText("start page");
    expect(screen.queryByRole("list", { name: en["shell.restaurants"] })).toBeNull();
    expect(screen.getByRole("link", { name: "Menuly" })).toBeDefined();
    expect(screen.queryByRole("img", { name: "Menuly" })).toBeNull();
  });

  it("switches between restaurants only for someone with several", async () => {
    frame([membership(restA, "Cafe A", owner)]);
    await menuButton();
    expect(screen.queryByRole("list", { name: en["shell.restaurants"] })).toBeNull();
    cleanup();

    frame([membership(restA, "Cafe A", owner), membership(restB, "Cafe B", owner)]);
    const list = await screen.findByRole("list", { name: en["shell.restaurants"] });
    expect(within(list).getByRole("link", { name: "Cafe A" }).getAttribute("aria-current")).toBe(
      "true",
    );
    expect(within(list).getByRole("link", { name: "Cafe B" }).getAttribute("href")).toBe(
      `/r/${restB}`,
    );
  });
});
