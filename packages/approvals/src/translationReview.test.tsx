import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { ReviewList } from "./ReviewList";
import {
  REQ,
  adminBase,
  base,
  hash,
  id,
  renderReview,
  request,
  rid,
  session,
} from "./reviewFixtures";
import type { Routes } from "./reviewFixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const GET = `GET ${base}/review-requests/${REQ}`;
const DECIDE = `POST ${base}/review-requests/${REQ}/decisions`;
const ADMIN_GET = `GET ${adminBase}/review-requests/${REQ}`;
const EXTERNAL = `POST ${adminBase}/review-requests/${REQ}/external-approvals`;
const MEMBERS = `GET ${adminBase}/members`;
const posts = <T extends { method: string }>(seen: T[]) => seen.filter((s) => s.method === "POST");

const text = (name: string, over: Record<string, unknown> = {}) => ({
  name,
  description: "",
  portion: "",
  ingredients: [] as string[],
  ...over,
});

function translation(n: number, english: string, over: Record<string, unknown> = {}) {
  return {
    target_id: id(600 + n),
    decision: "pending",
    comment: null,
    decided_at: null,
    subject_type: "item",
    source: text(english),
    live: null,
    text: text(`ಅನುವಾದ ${n}`),
    content_sha256: hash(n),
    ...over,
  };
}

function translationRequest(
  translations: ReturnType<typeof translation>[],
  over: Record<string, unknown> = {},
) {
  return {
    body: request([], {
      title: "Kannada",
      locale: "kn",
      translations,
      target_count: translations.length,
      pending_count: translations.filter((t) => t.decision === "pending").length,
      ...over,
    }),
  };
}

const members = {
  body: {
    members: [
      {
        user_id: id(40),
        full_name: "Owner Person",
        email: "owner@example.test",
        role: "owner",
        status: "active",
        can_approve: true,
      },
    ],
  },
};

const card = async (english: string) =>
  (await screen.findByRole("heading", { level: 2, name: english })).closest("li") as HTMLElement;

const APPROVER = ["content.approve", "translation.approve"];
const TEAM = ["restaurants.content.approve", "restaurants.translation.approve"];

function open(routes: Routes, caps = APPROVER) {
  return renderReview(routes, { caps });
}

describe("translation review", () => {
  it("shows English beside the proposal", async () => {
    open({
      [GET]: translationRequest([
        translation(1, "Masala Dosa", {
          source: text("Masala Dosa", { portion: "2 pieces", ingredients: ["Rice"] }),
          text: text("ಮಸಾಲೆ ದೋಸೆ", { portion: "2 ತುಂಡು", ingredients: ["ಅಕ್ಕಿ"] }),
        }),
      ]),
    });
    const row = await card("Masala Dosa");
    expect(screen.getByText("Language: Kannada")).toBeDefined();
    expect(within(row).getByText("ಮಸಾಲೆ ದೋಸೆ").getAttribute("lang")).toBe("kn");
    expect(within(row).getByText("2 pieces").getAttribute("lang")).toBe("en");
    expect(within(row).getByText("2 ತುಂಡು")).toBeDefined();
    expect(within(row).getByText("ಅಕ್ಕಿ")).toBeDefined();
    expect(within(row).queryByText("Description")).toBeNull();
    expect(within(row).queryByText("Approved now:")).toBeNull();
  });

  it("shows the earlier approved text when there is one", async () => {
    open({
      [GET]: translationRequest([translation(1, "Masala Dosa", { live: text("ಹಳೆಯ ದೋಸೆ") })]),
    });
    const row = await card("Masala Dosa");
    expect(within(row).getByText("ಹಳೆಯ ದೋಸೆ")).toBeDefined();
    expect(within(row).getByText("Approved now:")).toBeDefined();
  });

  it("approve all sends every pending translation with its hash", async () => {
    const seen = open({
      [GET]: translationRequest([
        translation(1, "Masala Dosa"),
        translation(2, "Idli"),
        translation(3, "Vada", { decision: "approved" }),
      ]),
      [DECIDE]: { status: 204 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Approve all (2)" }));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({
      body: {
        decisions: [
          { target_id: id(601), decision: "approved", content_sha256: hash(1) },
          { target_id: id(602), decision: "approved", content_sha256: hash(2) },
        ],
      },
    });
  });

  it("comment on one entry", async () => {
    const seen = open({
      [GET]: translationRequest([translation(1, "Masala Dosa")]),
      [DECIDE]: { status: 204 },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Request changes: Masala Dosa" }));
    fireEvent.change(screen.getByLabelText("Comment: Masala Dosa"), {
      target: { value: "Use the local word" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    await waitFor(() => expect(posts(seen).length).toBe(1));
    expect(posts(seen)[0]).toMatchObject({
      body: {
        decisions: [
          {
            target_id: id(601),
            decision: "changes_requested",
            comment: "Use the local word",
          },
        ],
      },
    });
  });

  it("source changed is explained, with no buttons", async () => {
    open({
      [GET]: translationRequest([
        translation(1, "Masala Dosa", { decision: "source_changed" }),
        translation(2, "Idli"),
      ]),
    });
    const row = await card("Masala Dosa");
    expect(
      within(row).getByText("The English changed; a new translation will be sent."),
    ).toBeDefined();
    expect(within(row).queryByRole("button")).toBeNull();
  });

  it("a removed subject keeps its language and is not called an item", async () => {
    open({
      [GET]: translationRequest([
        translation(1, "Masala Dosa", {
          decision: "item_archived",
          subject_type: "category_name",
          source: text(""),
        }),
      ]),
    });
    const row = await card("ಅನುವಾದ 1");
    expect(
      within(row).getByRole("heading", { level: 2, name: "ಅನುವಾದ 1" }).getAttribute("lang"),
    ).toBe("kn");
    expect(
      within(row).getByText("Removed from the menu; there is nothing to decide."),
    ).toBeDefined();
  });

  it("a restaurant user without the translation capability only reads", async () => {
    open({ [GET]: translationRequest([translation(1, "Masala Dosa")]) }, ["content.approve"]);
    const row = await card("Masala Dosa");
    expect(within(row).queryByRole("button")).toBeNull();
  });

  it("the team decides nothing", async () => {
    renderReview(
      { [ADMIN_GET]: translationRequest([translation(1, "Masala Dosa")]), [MEMBERS]: members },
      { api: "admin", caps: TEAM },
    );
    const row = await card("Masala Dosa");
    expect(within(row).queryByRole("button")).toBeNull();
    expect(screen.queryByRole("group", { name: /agreement/i })).toBeNull();
  });

  it("retries the read of the restaurant's people", async () => {
    let reads = 0;
    renderReview(
      {
        [ADMIN_GET]: translationRequest([translation(1, "Masala Dosa")]),
        [MEMBERS]: () => {
          reads += 1;
          return reads === 1 ? problem(500, "internal") : members;
        },
      },
      { api: "admin", caps: ["content.external_approval.record"] },
    );
    expect(await screen.findByText("The restaurant's people could not be loaded.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    fireEvent.click(
      await screen.findByRole("button", { name: "Record the restaurant's approval" }),
    );
    expect(
      await screen.findByRole("option", { name: "Owner Person (owner@example.test)" }),
    ).toBeDefined();
    expect(screen.queryByText("The restaurant's people could not be loaded.")).toBeNull();
  });

  it("records an external approval", async () => {
    const seen = renderReview(
      {
        [ADMIN_GET]: translationRequest([
          translation(1, "Masala Dosa"),
          translation(2, "Idli", { decision: "approved" }),
        ]),
        [MEMBERS]: members,
        [EXTERNAL]: { status: 204 },
      },
      { api: "admin", caps: ["content.external_approval.record"] },
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Record the restaurant's approval" }),
    );
    await screen.findByRole("option", { name: "Owner Person (owner@example.test)" });
    fireEvent.change(screen.getByLabelText("Who approved"), { target: { value: id(40) } });
    fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "phone" } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T11:00" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Agreed on a call" },
    });
    expect(screen.queryByLabelText("Who agreed")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("The approval is recorded.")).toBeDefined();
    expect(posts(seen)[0]).toMatchObject({
      body: {
        approver_user_id: id(40),
        evidence: { method: "phone", note: "Agreed on a call" },
        translations: [{ target_id: id(601), content_sha256: hash(1) }],
      },
    });
  });

  it("the form for an outside approval closes again", async () => {
    renderReview(
      {
        [ADMIN_GET]: translationRequest([translation(1, "Masala Dosa")]),
        [MEMBERS]: members,
      },
      { api: "admin", caps: ["content.external_approval.record"] },
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Record the restaurant's approval" }),
    );
    expect(screen.getAllByRole("group", { name: /agreement/i })).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("group", { name: /agreement/i })).toBeNull();
  });

  it("an external approval by the translator is refused with a reason", async () => {
    renderReview(
      {
        [ADMIN_GET]: translationRequest([translation(1, "Masala Dosa")]),
        [MEMBERS]: members,
        [EXTERNAL]: problem(409, "own_edit"),
      },
      { api: "admin", caps: ["content.external_approval.record"] },
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Record the restaurant's approval" }),
    );
    await screen.findByRole("option", { name: "Owner Person (owner@example.test)" });
    fireEvent.change(screen.getByLabelText("Who approved"), { target: { value: id(40) } });
    fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "phone" } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T11:00" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Agreed on a call" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect((await screen.findByRole("alert")).textContent).toContain(
      "You wrote one of these translations",
    );
  });

  it("external approval hidden without the capability", async () => {
    renderReview(
      {
        [ADMIN_GET]: translationRequest([translation(1, "Masala Dosa")]),
        [MEMBERS]: members,
      },
      { api: "admin", caps: TEAM },
    );
    await card("Masala Dosa");
    expect(screen.queryByRole("button", { name: "Record the restaurant's approval" })).toBeNull();
  });

  it("the list shows the language", async () => {
    const { client } = scripted({
      "GET /api/auth/session": session("restaurant", "en", APPROVER),
      [`GET ${base}/review-requests`]: {
        body: {
          review_requests: [
            {
              id: REQ,
              title: "December",
              state: "sent_to_owner",
              locale: "kn",
              pending_count: 0,
              sent_at: null,
            },
          ],
        },
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <ReviewList api="restaurant" rid={rid} reviewPath={(n) => `/reviews/${n}`} />
      </AuthGate>,
      "/",
      "en",
    );
    const row = (await screen.findByRole("link", { name: "December" })).closest("li");
    expect(within(row as HTMLElement).getByText("Kannada")).toBeDefined();
  });
});
