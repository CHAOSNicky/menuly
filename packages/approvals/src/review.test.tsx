import { cleanup, configure, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { LocaleProvider } from "@menuly/i18n";
import type { UILocale } from "@menuly/i18n";
import { formatRupees } from "./format";
import { ReviewList } from "./ReviewList";
import { RevisionDiff } from "./RevisionDiff";
import {
  REQ,
  adminBase,
  base,
  content,
  hash,
  id,
  PRICES,
  renderReview,
  request,
  rid,
  session,
  target,
} from "./reviewFixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const GET = `GET ${base}/review-requests/${REQ}`;
const DECIDE = `POST ${base}/review-requests/${REQ}/decisions`;
const posts = <T extends { method: string }>(seen: T[]) => seen.filter((s) => s.method === "POST");

function diff(props: Partial<Parameters<typeof RevisionDiff>[0]>, locale: UILocale = "en") {
  return render(
    <LocaleProvider locale={locale}>
      <RevisionDiff
        approved={null}
        revision={content()}
        changedFields={[]}
        entries={PRICES}
        {...props}
      />
    </LocaleProvider>,
  );
}

describe("revision diff", () => {
  it("shows only changed fields for an edited item", () => {
    diff({
      approved: content(),
      revision: content({ description_en: "Crisp and thin" }),
      changedFields: ["description_en"],
    });
    expect(screen.getByText("Description")).toBeDefined();
    expect(screen.getByText("Crisp and thin")).toBeDefined();
    expect(screen.queryByText("Name")).toBeNull();
    expect(screen.queryByText("Masala Dosa")).toBeNull();
    expect(screen.queryByText("New item")).toBeNull();
  });

  it("new item shows all fields", () => {
    diff({
      approved: null,
      revision: content({ description_en: "Crisp", portion_en: "2 pieces" }),
      changedFields: ["name_en", "description_en", "portion_en"],
    });
    expect(screen.getByText("New item")).toBeDefined();
    for (const label of ["Name", "Description", "Portion", "Dietary class", "Allergens"]) {
      expect(screen.getByText(label)).toBeDefined();
    }
    expect(screen.getByText("Masala Dosa")).toBeDefined();
    expect(screen.getByText("Vegetarian")).toBeDefined();
  });

  it("not provided is never shown as none", () => {
    diff({
      approved: content({ allergen_state: "contains" }),
      revision: content({ allergen_state: "not_provided", allergen_codes: [] }),
      changedFields: ["allergen_state", "allergen_codes"],
    });
    expect(screen.getByText("Allergen information not provided")).toBeDefined();
    expect(screen.queryByText(/none/i)).toBeNull();
    cleanup();
    diff({
      approved: content({ allergen_state: "not_provided", allergen_codes: [] }),
      revision: content({ allergen_state: "none_confirmed", allergen_codes: [] }),
      changedFields: ["allergen_state"],
    });
    expect(screen.getByText("None, confirmed by the restaurant")).toBeDefined();
  });

  it("shows an offer against the regular price with its end date", () => {
    diff({
      approved: content(),
      revision: content({
        offers: [{ price_entry_id: id(302), amount_paise: 9900 }],
        offer_valid_to: "2026-12-31T10:00:00Z",
      }),
      changedFields: ["offers", "offer_valid_to"],
    });
    expect(screen.getByText("Full: ₹120 → ₹99, until 31 Dec")).toBeDefined();
  });

  it("shows removed offers", () => {
    diff({
      approved: content({ offers: [{ price_entry_id: id(302), amount_paise: 9900 }] }),
      revision: content(),
      changedFields: ["offers"],
    });
    expect(screen.getByText("No offers")).toBeDefined();
  });
});

describe("review screen", () => {
  it("shows only the changed fields of an edited item, against what is approved", async () => {
    const t = target(1, {
      approved: {
        revision_id: id(1),
        revision_no: 1,
        content_sha256: "a".repeat(64),
        content: content(),
        dietary_state: "none",
      },
      content: content({ description_en: "Crisp and thin" }),
      changed_fields: ["description_en"],
    });
    renderReview({ [GET]: { body: request([t]) } });
    expect(await screen.findByText("Crisp and thin")).toBeDefined();
    expect(screen.queryByText("New item")).toBeNull();
    expect(screen.getByRole("heading", { name: "Masala Dosa" })).toBeDefined();
  });

  it("approve all sends every pending target with its hash", async () => {
    const decided = target(3, { decision: "approved", decided_at: "2026-12-20T05:00:00Z" });
    const seen = renderReview({
      [GET]: { body: request([target(1), target(2), decided]) },
      [DECIDE]: { status: 204 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Approve all (2)" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(posts(seen)[0]?.body).toEqual({
      decisions: [
        { target_id: id(601), decision: "approved", content_sha256: hash(1) },
        { target_id: id(602), decision: "approved", content_sha256: hash(2) },
      ],
    });
    expect(await screen.findByText("All waiting items approved.")).toBeDefined();
  });

  it("approves one item with its own hash", async () => {
    const seen = renderReview({
      [GET]: {
        body: request([target(1), target(2, { content: content({ name_en: "Plain Dosa" }) })]),
      },
      [DECIDE]: { status: 204 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Approve: Plain Dosa" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(posts(seen)[0]?.body).toEqual({
      decisions: [{ target_id: id(602), decision: "approved", content_sha256: hash(2) }],
    });
  });

  it("decided items show their decision", async () => {
    renderReview({
      [GET]: {
        body: request(
          [
            target(1, { decision: "approved", decided_at: "2026-12-20T05:00:00Z" }),
            target(2, {
              decision: "changes_requested",
              comment: "Use the new photo",
              decided_at: "2026-12-20T05:00:00Z",
            }),
          ],
          { state: "partially_completed" },
        ),
      },
    });
    expect(await screen.findByText("Approved.")).toBeDefined();
    expect(screen.getByText("Changes requested.")).toBeDefined();
    expect(screen.getByText("Comment: Use the new photo")).toBeDefined();
    expect(screen.queryByRole("button", { name: /Approve/ })).toBeNull();
    expect(screen.getByText("Closed, with changes requested")).toBeDefined();
  });

  it("an archived item shows as archived and is left out of Approve all", async () => {
    const archived = target(3, {
      decision: "item_archived",
      decided_at: "2026-12-20T05:00:00Z",
      content: content({ name_en: "Plain Dosa" }),
    });
    const seen = renderReview({
      [GET]: { body: request([target(1), target(2), archived]) },
      [DECIDE]: { status: 204 },
    });
    expect(
      await screen.findByText(
        "Archived: this item was removed from the menu and needs no decision.",
      ),
    ).toBeDefined();
    // Nothing but the target's own text is on the screen (a comment in JSX would show).
    expect(document.body.textContent).not.toContain("//");
    expect(screen.queryByRole("button", { name: "Approve: Plain Dosa" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Approve all (2)" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(posts(seen)[0]?.body).toEqual({
      decisions: [
        { target_id: id(601), decision: "approved", content_sha256: hash(1) },
        { target_id: id(602), decision: "approved", content_sha256: hash(2) },
      ],
    });
  });

  it("a version replaced by a save says so and takes no decision", async () => {
    const replaced = target(3, {
      decision: "replaced",
      decided_at: "2026-12-20T05:00:00Z",
      content: content({ name_en: "Plain Dosa" }),
    });
    renderReview({ [GET]: { body: request([target(1), replaced]) } });
    expect(
      await screen.findByText(
        "Replaced: a newer version of this item was saved, so it needs no decision.",
      ),
    ).toBeDefined();
    expect(screen.queryByRole("button", { name: "Approve: Plain Dosa" })).toBeNull();
  });

  it("request changes needs a comment", async () => {
    const seen = renderReview({
      [GET]: { body: request([target(1)]) },
      [DECIDE]: { status: 204 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Request changes: Masala Dosa" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Write a comment of 1 to 1,000 characters.")).toBeDefined();
    expect(posts(seen)).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("Comment: Masala Dosa"), {
      target: { value: "  Use the new photo  " },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(posts(seen)[0]?.body).toEqual({
      decisions: [
        {
          target_id: id(601),
          decision: "changes_requested",
          content_sha256: hash(1),
          comment: "Use the new photo",
        },
      ],
    });
  });

  it("shows the server's comment error on the item", async () => {
    renderReview({
      [GET]: { body: request([target(1)]) },
      [DECIDE]: problem(422, "validation", { "decisions[0].comment": "comment_invalid" }),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Request changes: Masala Dosa" }));
    fireEvent.change(screen.getByLabelText("Comment: Masala Dosa"), { target: { value: "x" } });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(
      await screen.findByText("Use plain text of up to 1,000 characters in the comment."),
    ).toBeDefined();
  });

  it("reloads on 409 target_decided and names the items decided meanwhile", async () => {
    let reads = 0;
    renderReview({
      [GET]: () => {
        reads += 1;
        return {
          body: request([
            target(1),
            target(2, {
              content: content({ name_en: "Plain Dosa" }),
              ...(reads > 1 ? { decision: "approved" as const } : {}),
            }),
          ]),
        };
      },
      [DECIDE]: problem(409, "target_decided"),
    });
    fireEvent.click(await screen.findByRole("button", { name: /Approve all/ }));
    expect(
      await screen.findByText(
        "Plain Dosa was decided by someone else while you were looking at it. The latest version is shown; check it and decide again.",
      ),
    ).toBeDefined();
    expect(reads).toBe(2);
  });

  it("reloads on a closed request and removes the buttons", async () => {
    let reads = 0;
    renderReview({
      [GET]: () => {
        reads += 1;
        return {
          body:
            reads === 1
              ? request([target(1)])
              : request([target(1, { decision: "approved" })], { state: "completed" }),
        };
      },
      [DECIDE]: problem(409, "review_closed"),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Approve: Masala Dosa" }));
    expect(
      await screen.findByText("This request is closed. The latest version is shown."),
    ).toBeDefined();
    expect(screen.queryByRole("button", { name: /Approve/ })).toBeNull();
  });

  it("shows loading, error with retry, and not found", async () => {
    let attempt = 0;
    renderReview({
      [GET]: () => {
        attempt += 1;
        return attempt === 1 ? problem(500, "internal") : { body: request([target(1)]) };
      },
    });
    expect(await screen.findByText("The review request could not be loaded.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("heading", { name: "December menu" })).toBeDefined();
    cleanup();
    renderReview({ [GET]: problem(404, "not_found") });
    expect(
      await screen.findByText("This review request does not exist or is not open to you."),
    ).toBeDefined();
  });

  it("buttons carry their visible text in their name, in English and Kannada", async () => {
    renderReview({ [GET]: { body: request([target(1)]) } }, { locale: "kn" });
    for (const [visible, name] of [
      ["ಅನುಮೋದಿಸಿ", "ಅನುಮೋದಿಸಿ: Masala Dosa"],
      ["ಬದಲಾವಣೆ ಕೋರಿ", "ಬದಲಾವಣೆ ಕೋರಿ: Masala Dosa"],
    ] as const) {
      const button = await screen.findByRole("button", { name });
      expect(button.textContent).toBe(visible);
      expect(name).toContain(visible);
    }
    cleanup();
    renderReview({ [GET]: { body: request([target(1)]) } });
    const approve = await screen.findByRole("button", { name: "Approve: Masala Dosa" });
    expect(approve.textContent).toBe("Approve");
    const changes = screen.getByRole("button", { name: "Request changes: Masala Dosa" });
    expect(changes.textContent).toBe("Request changes");
  });
});

describe("review screen for the Menuly team", () => {
  const MEMBERS = {
    members: [
      {
        id: id(701),
        user_id: id(801),
        email: "owner@example.test",
        full_name: "Owner One",
        role: "owner",
        is_owner: true,
        status: "active",
        version: 1,
        created_at: "2026-12-01T00:00:00Z",
        can_approve: true,
      },
    ],
  };
  const AGET = `GET ${adminBase}/review-requests/${REQ}`;
  const ADECIDE = `POST ${adminBase}/review-requests/${REQ}/decisions`;

  it("records the restaurant's agreement with the decisions", async () => {
    const seen = renderReview(
      {
        [AGET]: { body: request([target(1)]) },
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [ADECIDE]: { status: 204 },
      },
      { api: "admin", caps: ["restaurants.access_all", "restaurants.content.approve"] },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve: Masala Dosa" }));
    expect((await screen.findAllByText("Fill in this field.")).length).toBeGreaterThan(0);
    expect(posts(seen)).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "phone" } });
    fireEvent.change(await screen.findByLabelText("Who agreed"), {
      target: { value: id(801) },
    });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Agreed by phone" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Approve: Masala Dosa" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    expect(posts(seen)[0]?.body).toMatchObject({
      decisions: [{ target_id: id(601), decision: "approved" }],
      evidence: {
        method: "phone",
        agreed_by_user_id: id(801),
        agreed_at: "2026-12-20T05:00:00Z",
        note: "Agreed by phone",
      },
    });
  });

  it("retries the read of the restaurant's people", async () => {
    let reads = 0;
    renderReview(
      {
        [AGET]: { body: request([target(1)]) },
        [`GET ${adminBase}/members`]: () => {
          reads += 1;
          return reads === 1 ? problem(500, "internal") : { body: MEMBERS };
        },
      },
      { api: "admin", caps: ["restaurants.access_all", "restaurants.content.approve"] },
    );
    expect(await screen.findByText("The restaurant's people could not be loaded.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(
      await screen.findByRole("option", { name: "Owner One (owner@example.test)" }),
    ).toBeDefined();
    expect(screen.queryByText("The restaurant's people could not be loaded.")).toBeNull();
  });

  it("keeps the evidence between decisions", async () => {
    let reads = 0;
    const seen = renderReview(
      {
        [AGET]: () => {
          reads += 1;
          return {
            body: request([target(1, reads > 1 ? { decision: "approved" } : {}), target(2)]),
          };
        },
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [ADECIDE]: { status: 204 },
      },
      { api: "admin", caps: ["restaurants.access_all", "restaurants.content.approve"] },
    );
    fireEvent.change(await screen.findByLabelText("How it was agreed"), {
      target: { value: "phone" },
    });
    fireEvent.change(await screen.findByLabelText("Who agreed"), { target: { value: id(801) } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Agreed by phone" },
    });
    fireEvent.click(screen.getAllByRole("button", { name: /^Approve: / })[0] as HTMLElement);
    await waitFor(() => expect(posts(seen)).toHaveLength(1));
    await waitFor(() =>
      expect(screen.getAllByRole("button", { name: /^Approve: / })).toHaveLength(1),
    );
    expect((screen.getByLabelText("How it was agreed") as HTMLSelectElement).value).toBe("phone");
    expect((screen.getByLabelText("Note on what was agreed") as HTMLTextAreaElement).value).toBe(
      "Agreed by phone",
    );
    fireEvent.click(screen.getByRole("button", { name: "Approve: Masala Dosa" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(2));
    expect(posts(seen)[1]?.body).toMatchObject({
      evidence: { method: "phone", agreed_by_user_id: id(801), note: "Agreed by phone" },
    });
  });

  it("shows an error when the restaurant's people cannot be loaded", async () => {
    renderReview(
      {
        [AGET]: { body: request([target(1)]) },
        [`GET ${adminBase}/members`]: problem(500, "internal"),
      },
      { api: "admin", caps: ["restaurants.access_all", "restaurants.content.approve"] },
    );
    expect(await screen.findByText("The restaurant's people could not be loaded.")).toBeDefined();
  });

  it("shows no decision controls without the capability", async () => {
    renderReview(
      { [AGET]: { body: request([target(1)]) } },
      { api: "admin", caps: ["restaurants.access_all"] },
    );
    expect(await screen.findByRole("heading", { name: "December menu" })).toBeDefined();
    expect(screen.queryByRole("button", { name: /Approve/ })).toBeNull();
  });
});

describe("review list", () => {
  const summary = (n: number, over: Record<string, unknown> = {}) => {
    const full = request([target(1)], { id: id(500 + n), title: `Menu update ${n}`, ...over });
    return Object.fromEntries(Object.entries(full).filter(([key]) => key !== "targets"));
  };
  function renderList(routes: Record<string, object>, locale: "en" | "kn" = "en") {
    const { client } = scripted({
      "GET /api/auth/session": session("restaurant", locale),
      ...routes,
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <ReviewList
          api="restaurant"
          rid={rid}
          reviewPath={(requestId) => `/reviews/${requestId}`}
        />
      </AuthGate>,
      "/",
      locale,
    );
  }

  it("lists the requests with their state and pending count", async () => {
    renderList({
      [`GET ${base}/review-requests`]: {
        body: {
          review_requests: [
            summary(1),
            summary(2, { state: "completed", pending_count: 0, sent_at: "2026-12-18T04:30:00Z" }),
          ],
        },
      },
    });
    const link = await screen.findByRole("link", { name: "Menu update 1" });
    expect(link.getAttribute("href")).toBe(`/reviews/${id(501)}`);
    expect(screen.getByText("Waiting for a decision")).toBeDefined();
    expect(screen.getByText("1 waiting")).toBeDefined();
    expect(screen.getByText("Completed")).toBeDefined();
    expect(screen.getByText("Sent 20 Dec 2026, 10:00")).toBeDefined();
  });

  it("shows the empty and error states", async () => {
    renderList({ [`GET ${base}/review-requests`]: { body: { review_requests: [] } } });
    expect(await screen.findByText("No review requests yet.")).toBeDefined();
    cleanup();
    renderList({ [`GET ${base}/review-requests`]: problem(500, "internal") });
    expect(await screen.findByText("The review requests could not be loaded.")).toBeDefined();
  });
});

describe("rupees", () => {
  it("groups the Indian way", () => {
    expect(formatRupees(12000)).toBe("₹120");
    expect(formatRupees(12050)).toBe("₹120.50");
    expect(formatRupees(100000000)).toBe("₹10,00,000");
  });
});
