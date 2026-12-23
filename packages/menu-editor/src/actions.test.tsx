import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { MenuScreen } from "./MenuScreen";
import { adminBase, base, id, item, menu, OWNER_CAPS, rid, session, setDraft } from "./fixtures";
import { renderForm } from "./testForm";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const without = (capability: string) => OWNER_CAPS.filter((c) => c !== capability);
const SAVE = `POST ${base}/items/${item.dosa}/revisions`;
const ADMIN_SAVE = `POST ${adminBase}/items/${item.dosa}/revisions`;
const REV = id(900);
const awaiting = () => setDraft(menu(), item.dosa, { state: "awaiting_approval" });
const posts = <T extends { method: string }>(seen: T[]) => seen.filter((s) => s.method === "POST");
const saved = (state: string) => (s: { body: unknown }) => ({
  body: {
    revision_id: REV,
    revision_no: 1,
    version: 2,
    state,
    review_comment: null,
    content_sha256: "a".repeat(64),
    content: (s.body as { content: object }).content,
    provenance: {},
    dietary_state: "needed",
  },
});

describe("Save and withdraw on the item form", () => {
  it("the Owner saves with the draft ID and version, and the item is approved", async () => {
    const seen = renderForm({ [SAVE]: saved("approved") }, { itemId: item.dosa });
    fireEvent.change(await screen.findByLabelText("Description"), { target: { value: "Crisp" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved. The menu is not live yet.")).toBeDefined();
    expect(posts(seen)[0]?.body).toMatchObject({
      draft_id: REV,
      version: 1,
      content: { name_en: "Masala Dosa", description_en: "Crisp", offers: [] },
    });
    expect(posts(seen)[0]?.body).not.toHaveProperty("action");
  });

  it("there is one Save button and none to approve, submit or send", async () => {
    renderForm({}, { itemId: item.dosa });
    await screen.findByRole("button", { name: "Save" });
    expect(screen.queryByRole("button", { name: /approve|submit|send|draft/i })).toBeNull();
  });

  it("a restaurant user who cannot approve cannot save", async () => {
    renderForm({}, { itemId: item.dosa, caps: without("content.approve") });
    expect(
      await screen.findByText("You do not have permission to change this item."),
    ).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  it("the team's save during onboarding says the draft is saved", async () => {
    renderForm(
      { [ADMIN_SAVE]: saved("draft") },
      { itemId: item.dosa, api: "admin", caps: ["restaurants.draft.edit"] },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(await screen.findByText("Draft saved.")).toBeDefined();
  });

  it("changing Jain-friendly without the dietary permission disables Save", async () => {
    renderForm({}, { itemId: item.dosa, caps: without("content.dietary_attributes.set") });
    fireEvent.click(await screen.findByLabelText("Jain-friendly"));
    expect((screen.getByRole("button", { name: "Save" }) as HTMLButtonElement).disabled).toBe(true);
    expect(
      screen.getByText(
        "Changing Jain-friendly or Vegan needs the permission to set dietary attributes.",
      ),
    ).toBeDefined();
  });

  it("a waiting version stays editable: a Save replaces it", async () => {
    renderForm({}, { itemId: item.dosa, menuBody: awaiting() });
    expect(await screen.findByLabelText("Description")).toBeDefined();
    expect(screen.getByRole("button", { name: "Save" })).toBeDefined();
    // The restaurant withdraws only a draft or a returned version.
    expect(screen.queryByRole("button", { name: "Withdraw" })).toBeNull();
  });

  it("a version held by a review request reloads the item and says so", async () => {
    let reads = 0;
    renderForm(
      {
        [ADMIN_SAVE]: problem(409, "revision_locked"),
        [`GET ${adminBase}/menu`]: () => {
          reads += 1;
          return { body: awaiting() };
        },
      },
      { itemId: item.dosa, api: "admin", caps: ["restaurants.draft.edit"] },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(
      await screen.findByText(
        "This item is in review and cannot be edited. The latest version is shown.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
  });

  it("an unknown 409 code reloads the item with the version conflict message", async () => {
    renderForm({ [SAVE]: problem(409, "something_new") }, { itemId: item.dosa });
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(
      await screen.findByText(
        "Someone else saved this item. The latest version is shown; try again.",
      ),
    ).toBeDefined();
  });

  it("changes requested shows the comment above an editable form", async () => {
    const m = setDraft(menu(), item.dosa, {
      state: "changes_requested",
      review_comment: "Please add the half price",
    });
    renderForm({}, { itemId: item.dosa, menuBody: m });
    expect(await screen.findByText("Changes were requested:")).toBeDefined();
    expect(screen.getByText("Please add the half price")).toBeDefined();
    expect(screen.getByLabelText("Description")).toBeDefined();
  });

  it("withdraw asks for confirmation first", async () => {
    const seen = renderForm(
      { [`POST ${base}/revisions/${REV}/withdraw`]: { status: 204 } },
      { itemId: item.dosa },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Withdraw" }));
    expect(screen.getByText("Withdraw this revision? Its content is discarded.")).toBeDefined();
    expect(posts(seen)).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Withdrawn.")).toBeDefined();
    expect(posts(seen)).toHaveLength(1);
  });

  it("the buttons are named by their visible labels in Kannada", async () => {
    renderForm({}, { itemId: item.dosa, locale: "kn" });
    expect(await screen.findByRole("button", { name: "ಉಳಿಸಿ" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "ಹಿಂಪಡೆಯಿರಿ" }));
    expect(screen.getByRole("button", { name: "ಖಚಿತಪಡಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ರದ್ದುಮಾಡಿ" })).toBeDefined();
  });
});

describe("item status on the menu", () => {
  it("shows the state of each item's open revision, or Approved", async () => {
    const m = menu();
    setDraft(m, item.dosa, { state: "awaiting_approval" });
    setDraft(m, item.coffee, { state: "changes_requested" });
    const special = m.categories[0]?.items[1];
    if (special) {
      Object.assign(special, {
        draft: null,
        approved: { revision_id: id(800), revision_no: 1, content: {} },
      });
    }
    const { client } = scripted({
      "GET /api/auth/session": session(OWNER_CAPS),
      [`GET ${base}/menu`]: { body: m },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <MenuScreen rid={rid} api="restaurant" itemPath={(iid) => `/menu/items/${iid}`} />
      </AuthGate>,
      "/",
    );
    expect(await screen.findByText("Awaiting approval")).toBeDefined();
    expect(screen.getByText("Changes requested")).toBeDefined();
    expect(screen.getByText("Approved")).toBeDefined();
    expect(screen.queryByText("Draft, not yet approved")).toBeNull();
  });
});
