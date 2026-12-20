import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { ME, OTHER, RID, TEAM_CAPS, member, mount, setup } from "../testkit";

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
};

function item(n: number, name: string, state: string | null) {
  return {
    id: id(100 + n),
    category_id: id(50),
    price_mode: "listed",
    prices: [],
    availability: "available",
    unavailable_display: null,
    visibility: "visible",
    version: 1,
    name,
    approved: null,
    draft:
      state === null
        ? null
        : {
            revision_id: id(200 + n),
            revision_no: 1,
            version: 1,
            state,
            review_comment: null,
            content_sha256: "a".repeat(64),
            content: { ...content, name_en: name },
            provenance: {},
          },
  };
}

const MENU = {
  settings: { tax_display: "inclusive", unavailable_default: "hide", version: 1 },
  categories: [
    {
      id: id(50),
      name: "Mains",
      sort_order: 1,
      visibility: "visible",
      version: 1,
      items: [
        item(1, "Masala Dosa", "draft"),
        item(2, "Idli", "awaiting_approval"),
        item(3, "Vada", null),
        item(4, "Pongal", "changes_requested"),
        item(5, "Upma", "internal_review"),
      ],
    },
  ],
};

const ASSIGNEES = {
  body: {
    assignees: [
      { id: ME, full_name: "Test User" },
      { id: OTHER, full_name: "Other Admin" },
    ],
  },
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

const builderRoutes = {
  [`GET ${ADMIN}/menu`]: { body: MENU },
  "GET /api/admin/review-assignees": ASSIGNEES,
};

describe("review queue", () => {
  it("queue filters by assignee", async () => {
    const seen = mount(
      CAPS,
      {
        "GET /api/admin/review-requests": { body: { review_requests: [queueRow()] } },
      },
      "/reviews",
    );
    const link = await screen.findByRole("link", { name: "December menu" });
    expect(link.getAttribute("href")).toBe(`/restaurants/${RID}/reviews/${REQ}`);
    expect(screen.getByText("Cafe Detail")).toBeDefined();
    expect(screen.getByText("1 waiting, 0 approved, 0 with changes requested")).toBeDefined();
    const first = seen.find((s) => s.path === "/api/admin/review-requests");
    expect(first?.search).toContain("assignee=me");
    expect(first?.search).toContain("state=open");

    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: "unassigned" } });
    await waitFor(() =>
      expect(seen.some((s) => s.search.includes("assignee=unassigned"))).toBe(true),
    );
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

describe("request builder", () => {
  const NEW = `/restaurants/${RID}/reviews/new`;

  it("builder lists only items with an open revision", async () => {
    mount(CAPS, builderRoutes, NEW);
    expect(await screen.findByRole("checkbox", { name: "Masala Dosa" })).toBeDefined();
    expect(screen.getByRole("checkbox", { name: "Idli" })).toBeDefined();
    expect(screen.getByRole("checkbox", { name: "Upma" })).toBeDefined();
    expect(screen.queryByRole("checkbox", { name: "Vada" })).toBeNull();
    expect(screen.queryByRole("checkbox", { name: "Pongal" })).toBeNull();
    expect(screen.getByText("Awaiting approval")).toBeDefined();
    expect((await screen.findByLabelText("Assigned to")).textContent).toContain("Other Admin");
  });

  it("send needs at least one item", async () => {
    const seen = mount(CAPS, builderRoutes, NEW);
    fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "December" } });
    fireEvent.click(screen.getByRole("button", { name: "Send to the restaurant" }));
    expect(await screen.findByText("Choose at least one item.")).toBeDefined();
    expect(seen.filter((s) => s.method === "POST")).toHaveLength(0);
  });

  it("creates the request and sends it", async () => {
    const seen = mount(
      CAPS,
      {
        ...builderRoutes,
        [`POST ${ADMIN}/review-requests`]: { status: 201, body: summary({ version: 0 }) },
        [`POST ${ADMIN}/review-requests/${REQ}/send`]: { status: 204 },
        [`GET ${ADMIN}/review-requests/${REQ}`]: {
          body: { ...summary({ state: "sent_to_owner" }), targets: [target(1)] },
        },
        [`GET ${ADMIN}/members`]: {
          body: { members: [member(id(801), "Owner One", "owner", "active")] },
        },
      },
      NEW,
    );
    fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "December" } });
    fireEvent.click(screen.getByRole("checkbox", { name: "Masala Dosa" }));
    fireEvent.change(screen.getByLabelText("Assigned to"), { target: { value: OTHER } });
    fireEvent.click(screen.getByRole("button", { name: "Send to the restaurant" }));
    await waitFor(() =>
      expect(seen.filter((s) => s.method === "POST" && s.path.endsWith("/send"))).toHaveLength(1),
    );
    const posts = seen.filter((s) => s.method === "POST");
    expect(posts[0]?.body).toEqual({
      title: "December",
      assigned_to: OTHER,
      revision_ids: [id(201)],
    });
    expect(posts[1]?.body).toEqual({ version: 0 });
    expect(await screen.findByText("Waiting for a decision")).toBeDefined();
  });

  it("maps the field errors of the server", async () => {
    mount(
      CAPS,
      {
        ...builderRoutes,
        [`POST ${ADMIN}/review-requests`]: problem(422, "validation", {
          title: "title_required",
          assigned_to: "assignee_invalid",
        }),
      },
      NEW,
    );
    fireEvent.click(await screen.findByRole("checkbox", { name: "Idli" }));
    fireEvent.change(screen.getByLabelText("Title"), { target: { value: "x" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Enter a title.")).toBeDefined();
    expect(screen.getByText("Choose an active team member.")).toBeDefined();
  });
});

describe("a saved request", () => {
  const PAGE = `/restaurants/${RID}/reviews/${REQ}`;
  const GET = `GET ${ADMIN}/review-requests/${REQ}`;

  it("stale version reloads", async () => {
    let reads = 0;
    const seen = mount(
      CAPS,
      {
        ...builderRoutes,
        [GET]: () => {
          reads += 1;
          return {
            body: {
              ...summary({ version: reads === 1 ? 3 : 4, title: reads === 1 ? "Old" : "Newer" }),
              targets: [target(1)],
            },
          };
        },
        [`PATCH ${ADMIN}/review-requests/${REQ}`]: problem(409, "version_conflict"),
      },
      PAGE,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(
      await screen.findByText(
        "Someone else changed this request. The latest version is shown; check it and try again.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
    expect((screen.getByLabelText("Title") as HTMLInputElement).value).toBe("Newer");
    const patch = seen.find((s) => s.method === "PATCH");
    expect(patch?.body).toMatchObject({ version: 3, revision_ids: [id(201)] });
  });

  const sent = {
    ...summary({ state: "sent_to_owner", sent_at: "2026-12-20T04:30:00Z" }),
    targets: [target(1)],
  };

  it("on-behalf decision needs evidence", async () => {
    const seen = mount(
      [...CAPS, "restaurants.content.approve"],
      {
        [GET]: { body: sent },
        [`GET ${ADMIN}/members`]: {
          body: { members: [member(id(801), "Owner One", "owner", "active")] },
        },
        [`POST ${ADMIN}/review-requests/${REQ}/decisions`]: { status: 204 },
      },
      PAGE,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve: Masala Dosa" }));
    expect((await screen.findAllByText("Fill in this field.")).length).toBeGreaterThan(0);
    expect(seen.filter((s) => s.method === "POST")).toHaveLength(0);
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

describe("reviews for Support and Photographer", () => {
  const without = ["restaurants.access_all"];

  it("has no link and shows the 403 screen", async () => {
    mount(without, {}, "/reviews");
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
    expect(screen.queryByRole("link", { name: "Reviews" })).toBeNull();
  });

  it("shows the 403 screen for the builder", async () => {
    mount(["content.review"], {}, `/restaurants/${RID}/reviews/new`);
    expect(
      await screen.findByRole("heading", { name: "You are not allowed to open this page" }),
    ).toBeDefined();
  });

  it("lists Reviews in the navigation for the team", async () => {
    mount(CAPS, { "GET /api/admin/review-requests": { body: { review_requests: [] } } }, "/");
    const link = await screen.findByRole("link", { name: "Reviews" });
    expect(link.getAttribute("href")).toBe("/reviews");
  });
});
