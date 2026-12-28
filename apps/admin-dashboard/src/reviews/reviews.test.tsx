import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { OTHER, RID, TEAM_CAPS, detailRoutes, mount, setup } from "../testkit";

setup();

const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
const REQ = id(900);
const CAPS = [...TEAM_CAPS, "content.review", "review.request.send", "restaurants.draft.edit"];
const ADMIN = `/api/admin/restaurants/${RID}`;

const content = {
  name_en: "Masala Dosa",
  description_en: null,
  ingredients_en: [],
  portion_en: null,
  dietary_class: "veg",
  jain_friendly: false,
  vegan: false,
  allergen_state: "contains",
  allergen_codes: ["milk"],
  offers: [],
  offer_valid_from: null,
  offer_valid_to: null,
  cook_minutes: null,
  spice_level: null,
  serves_min: null,
  serves_max: null,
  calories_kcal: null,
  highlight: null,
  pairs_with: [],
};

function summary(over: Record<string, unknown> = {}) {
  return {
    id: REQ,
    title: "December menu",
    state: "draft",
    assigned_to: null,
    sent_at: null,
    first_viewed_at: null,
    closed_at: null,
    created_at: "2026-12-19T04:30:00Z",
    version: 3,
    target_count: 1,
    pending_count: 1,
    approved_count: 0,
    changes_requested_count: 0,
    ...over,
  };
}

function target(n: number) {
  return {
    target_id: id(600 + n),
    decision: "pending",
    comment: null,
    decided_at: null,
    item_id: id(100 + n),
    revision_id: id(200 + n),
    revision_no: 1,
    revision_state: "draft",
    content_sha256: String(n).repeat(64),
    content: { ...content, name_en: "Masala Dosa" },
    approved: null,
    changed_fields: ["name_en"],
    prices: [],
  };
}

const queueRow = (over: Record<string, unknown> = {}) => ({
  ...summary({ state: "sent_to_owner", sent_at: "2026-12-20T04:30:00Z" }),
  restaurant_id: RID,
  restaurant_name: "Cafe Detail",
  assignee_name: null,
  ...over,
});

describe("review queue", () => {
  it("queue shows the language", async () => {
    mount(
      CAPS,
      {
        "GET /api/admin/review-requests": {
          body: { review_requests: [queueRow({ locale: "ta" })] },
        },
      },
      "/reviews",
    );
    const row = (await screen.findByRole("link", { name: "December menu" })).closest("li");
    expect(within(row as HTMLElement).getByText("Tamil")).toBeDefined();
  });

  it("queue filters by assignee", async () => {
    const seen = mount(
      CAPS,
      {
        "GET /api/admin/review-requests": ({ search }) => ({
          body: {
            review_requests: search.includes("assignee=unassigned")
              ? [queueRow({ id: id(901), title: "Nobody's request", assignee_name: null })]
              : [queueRow({ assignee_name: "Other Admin", assigned_to: OTHER })],
          },
        }),
      },
      "/reviews",
    );
    const link = await screen.findByRole("link", { name: "December menu" });
    expect(link.getAttribute("href")).toBe(`/restaurants/${RID}/reviews/${REQ}`);
    expect(screen.getByText("Cafe Detail")).toBeDefined();
    expect(screen.getByText("Other Admin")).toBeDefined();
    expect(screen.getByText("1 waiting, 0 approved, 0 with changes requested")).toBeDefined();
    const first = seen.find((s) => s.path === "/api/admin/review-requests");
    expect(first?.search).toContain("assignee=me");
    expect(first?.search).toContain("state=open");

    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: "unassigned" } });
    expect(await screen.findByRole("link", { name: "Nobody's request" })).toBeDefined();
    expect(screen.queryByRole("link", { name: "December menu" })).toBeNull();
    expect(seen.some((s) => s.search.includes("assignee=unassigned"))).toBe(true);
    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: "any" } });
    await waitFor(() => expect(seen.some((s) => s.search.includes("assignee=any"))).toBe(true));
    fireEvent.change(screen.getByLabelText("State"), { target: { value: "closed" } });
    await waitFor(() =>
      expect(
        seen.some((s) => s.search.includes("assignee=any") && s.search.includes("state=closed")),
      ).toBe(true),
    );
  });

  it("shows the empty and error states", async () => {
    mount(
      CAPS,
      { "GET /api/admin/review-requests": { body: { review_requests: [] } } },
      "/reviews",
    );
    expect(await screen.findByText("No review requests match these filters.")).toBeDefined();
  });

  it("shows an error with a retry", async () => {
    mount(CAPS, { "GET /api/admin/review-requests": problem(500, "internal") }, "/reviews");
    expect(await screen.findByText("The review queue could not be loaded.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });
});

describe("a saved request", () => {
  const PAGE = `/restaurants/${RID}/reviews/${REQ}`;
  const GET = `GET ${ADMIN}/review-requests/${REQ}`;

  const sent = {
    ...summary({ state: "sent_to_owner", sent_at: "2026-12-20T04:30:00Z" }),
    targets: [target(1)],
  };

  // No one at Menuly decides for a restaurant, and a draft is no longer edited here.
  it("shows a draft with no decision and no way to send it", async () => {
    mount([...CAPS, "restaurants.content.approve"], { [GET]: { body: sent } }, PAGE);
    expect(await screen.findByRole("button", { name: "Cancel request" })).toBeDefined();
    expect(screen.queryByRole("button", { name: /^Approve|^Send|^Save/ })).toBeNull();
    cleanup();
    mount(CAPS, { [GET]: { body: { ...summary(), targets: [target(1)] } } }, PAGE);
    expect(await screen.findByRole("button", { name: "Cancel request" })).toBeDefined();
    expect(screen.queryByRole("button", { name: /^Approve|^Send|^Save/ })).toBeNull();
    expect(screen.queryByLabelText("Title")).toBeNull();
  });

  it("reads a request again after a stale cancel and cancels with the new version", async () => {
    let cancels = 0;
    const seen = mount(
      CAPS,
      {
        // Version 4 once someone else has changed it, which the first cancel finds out.
        [GET]: () => ({ body: { ...sent, version: cancels === 0 ? 3 : 4 } }),
        [`POST ${ADMIN}/review-requests/${REQ}/cancel`]: () => {
          cancels += 1;
          return cancels === 1 ? problem(409, "version_conflict") : { status: 204 };
        },
      },
      PAGE,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Cancel request" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, cancel the request" }));
    expect(await screen.findByText(/Someone else changed this request/)).toBeDefined();
    fireEvent.click(await screen.findByRole("button", { name: "Cancel request" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, cancel the request" }));
    await waitFor(() =>
      expect(seen.filter((s) => s.method === "POST").map((s) => s.body)).toEqual([
        { version: 3 },
        { version: 4 },
      ]),
    );
  });

  it("has no Cancel on a closed request", async () => {
    mount(CAPS, { [GET]: { body: { ...sent, state: "completed", pending_count: 0 } } }, PAGE);
    expect(await screen.findByRole("heading", { name: "December menu" })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Cancel request" })).toBeNull();
  });

  it("asks before cancelling a request", async () => {
    let cancelled = false;
    const seen = mount(
      CAPS,
      {
        [GET]: () => ({
          body: cancelled
            ? { ...sent, state: "cancelled", closed_at: "2026-12-20T05:00:00Z" }
            : sent,
        }),
        [`POST ${ADMIN}/review-requests/${REQ}/cancel`]: () => {
          cancelled = true;
          return { status: 204 };
        },
      },
      PAGE,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Cancel request" }));
    expect(screen.getByText(/Cancel this review request\?/)).toBeDefined();
    expect(seen.filter((s) => s.method === "POST")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Keep the request" }));
    expect(screen.queryByText(/Cancel this review request\?/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Cancel request" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, cancel the request" }));
    await waitFor(() =>
      expect(seen.find((s) => s.method === "POST")?.body).toEqual({ version: 3 }),
    );
    expect(await screen.findByText("The request was cancelled.")).toBeDefined();
    expect(within(document.body).queryByRole("button", { name: "Cancel request" })).toBeNull();
  });
});

// The capabilities of the system roles Support and Photographer (authz/roles.go).
const SUPPORT = [
  "restaurants.access_all",
  "restaurants.price.update",
  "restaurants.availability.update",
  "billing.records.view",
  "audit.view",
];
const PHOTOGRAPHER = ["photography.job.work", "photography.version.upload"];

describe.each([
  ["Support", SUPPORT],
  ["Photographer", PHOTOGRAPHER],
])("reviews for %s", (_name, caps) => {
  const FORBIDDEN = "You are not allowed to open this page";

  it.each([
    ["the queue", "/reviews"],
    ["the restaurant's requests", `/restaurants/${RID}/reviews`],
    ["a request", `/restaurants/${RID}/reviews/${REQ}`],
  ])("shows the 403 screen for %s and no link", async (_what, path) => {
    mount(caps, {}, path);
    expect(await screen.findByRole("heading", { name: FORBIDDEN })).toBeDefined();
    expect(screen.queryByRole("link", { name: "Reviews" })).toBeNull();
  });
});

describe("reviews navigation and links", () => {
  it("lists Reviews in the navigation for the team", async () => {
    mount(CAPS, { "GET /api/admin/review-requests": { body: { review_requests: [] } } }, "/");
    const link = await screen.findByRole("link", { name: "Reviews" });
    expect(link.getAttribute("href")).toBe("/reviews");
  });

  it("links the restaurant's requests only with review.request.send", async () => {
    mount(SUPPORT, detailRoutes(), `/restaurants/${RID}`);
    expect(await screen.findByRole("heading", { name: "Cafe Detail" })).toBeDefined();
    expect(screen.queryByRole("link", { name: "Review requests" })).toBeNull();
    cleanup();
    mount(CAPS, detailRoutes(), `/restaurants/${RID}`);
    expect(await screen.findByRole("link", { name: "Review requests" })).toBeDefined();
  });
});
