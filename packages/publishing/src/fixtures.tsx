import { AuthGate } from "@menuly/auth-ui";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { membership, sessionOf } from "@menuly/dashboard-shell/testing";
import type { ReactNode } from "react";

// Placeholders only.
export const rid = "00000000-0000-0000-0000-0000000000a1";
export const base = `/api/restaurants/${rid}`;
export const adminBase = `/api/admin/restaurants/${rid}`;

export const standing = (over: object = {}) => ({
  body: {
    state: "not_published",
    published_at: null,
    behind: false,
    approval_waiting: false,
    left_out: [],
    left_out_photos: 0,
    left_out_branding: false,
    ...over,
  },
});

export const menu = {
  template: "ember",
  main_colour: "",
  accent_colour: "",
  effects: false,
  logo: null,
  cover: null,
  google_rating: "",
  google_reviews: 0,
  name: { en: "E2E Cafe" },
  slogan: null,
  description: null,
  languages: ["en"],
  locality: "",
  city: "",
  tax_display: "inclusive",
  categories: [],
  words: {},
};

export const subscription = (over: object = {}) => ({
  body: {
    state: "trialing",
    trial_ends_on: "2027-01-28",
    paid_until: null,
    pauses_on: "2027-01-28",
    access_ends_on: null,
    paused_by_menuly: false,
    ...over,
  },
});

// A promise is a request that waits for its answer.
export type Routes = Record<string, Reply | ((s: { body: unknown }) => Reply | Promise<Reply>)>;

export function mount(
  ui: ReactNode,
  routes: Routes,
  who: { caps?: string[]; internal?: string[] } = {},
) {
  const session = who.internal
    ? sessionOf({ kind: "internal", internalCapabilities: who.internal })
    : sessionOf({
        kind: "restaurant",
        memberships: [membership(rid, "E2E Cafe", who.caps ?? [])],
      });
  const { client, seen } = scripted({ "GET /api/auth/session": session, ...routes });
  renderAt(
    <AuthGate app={who.internal ? "admin" : "restaurant"} client={client}>
      {ui}
    </AuthGate>,
    "/",
  );
  return seen;
}
