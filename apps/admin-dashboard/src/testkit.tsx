import { configure } from "@testing-library/react";
import { beforeEach, afterEach } from "vitest";
import { cleanup } from "@testing-library/react";
import { DashboardApp } from "@menuly/dashboard-shell";
import { sessionOf } from "@menuly/dashboard-shell/testing";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { routes } from "./routes";

// Helpers for the admin screens' tests. Values are placeholders.
export const RID = "00000000-0000-0000-0000-0000000000d1";
export const ME = "00000000-0000-0000-0000-000000000001";
export const OTHER = "00000000-0000-0000-0000-0000000000e2";

export const TEAM_CAPS = [
  "restaurants.access_all",
  "restaurants.create",
  "restaurants.profile.edit",
  "restaurants.members.manage",
  "members.ownership_transfer",
  "tenancy.slug.change",
];

export function setup() {
  configure({ asyncUtilTimeout: 4000 });
  beforeEach(() => {
    localStorage.clear();
    window.history.replaceState(null, "", "/");
  });
  afterEach(() => {
    cleanup();
    window.history.replaceState(null, "", "/");
  });
}

export type Handler = Reply | ((seen: { body: unknown; search: string }) => Reply | Promise<Reply>);

export function mount(caps: string[], extra: Record<string, Handler>, path: string) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({
      kind: "internal",
      totpEnrolled: true,
      internalCapabilities: caps,
    }),
    ...extra,
  });
  renderAt(<DashboardApp app="admin" routes={routes} client={client} />, path);
  return seen;
}

const contacts = {
  phone: null,
  whatsapp: null,
  email: null,
  address_line1: null,
  address_line2: null,
  locality: null,
  city: "Bengaluru",
  pincode: null,
  maps_url: null,
  version: 0,
};

function detail(over: Record<string, unknown> = {}) {
  return {
    id: RID,
    display_name: "Cafe Detail",
    slug: "cafe-detail",
    kind: "pilot",
    status: "onboarding",
    dashboard_access: "full",
    assigned_to: null,
    assignee_name: null,
    created_at: "2026-01-01T00:00:00Z",
    version: 4,
    public_url: "https://cafe-detail.menuly.localhost",
    slug_history: [{ slug: "cafe-old", retired_at: "2026-02-01T00:00:00Z" }],
    profile: contacts,
    ...over,
  };
}

export const assignees = {
  body: {
    assignees: [
      { id: ME, full_name: "Test User" },
      { id: OTHER, full_name: "Other Admin" },
    ],
  },
};

// The requests the restaurant page makes, for a test to extend.
export function detailRoutes(
  over: Record<string, unknown> = {},
  members: unknown[] = [],
): Record<string, Reply> {
  return {
    [`GET /api/admin/restaurants/${RID}`]: { body: detail(over) },
    [`GET /api/admin/restaurants/${RID}/profile`]: { body: contacts },
    // Where the onboarding stands, which the contacts form asks.
    [`GET /api/admin/restaurants/${RID}/menu`]: { body: { onboarding: "open" } },
    [`GET /api/admin/restaurants/${RID}/members`]: { body: { members } },
    "GET /api/admin/assignees": assignees,
    [`GET /api/admin/restaurants/${RID}/qr`]: {
      body: { url: "https://menuly.co.in/q/abcdefghjkmn" },
    },
  };
}

export function member(
  id: string,
  name: string,
  role: string,
  status: "active" | "invited",
  version = 1,
) {
  return {
    id: `m-${id}`,
    user_id: id,
    email: `${name.toLowerCase().replace(/ /g, ".")}@example.test`,
    full_name: name,
    role,
    is_owner: role === "owner",
    status,
    version,
    created_at: "2026-01-01T00:00:00Z",
    // As the server computes it: an active Owner or Manager (accounts here are active).
    can_approve: status === "active" && (role === "owner" || role === "manager"),
  };
}
