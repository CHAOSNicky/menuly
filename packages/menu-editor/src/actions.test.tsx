import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { MenuScreen } from "./MenuScreen";
import {
  adminBase,
  base,
  id,
  item,
  menu,
  OWNER_CAPS,
  rid,
  session,
  setApproved,
  setDraft,
} from "./fixtures";
import { renderForm } from "./testForm";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const APPROVER_CAPS = [...OWNER_CAPS, "content.approve", "content.dietary_attributes.set"];
const SAVE = `POST ${base}/items/${item.dosa}/revisions`;
const REV = id(900);
const HASH = "a".repeat(64);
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
    {
      id: id(702),
      user_id: id(802),
      email: "manager@example.test",
      full_name: "Manager Two",
      role: "manager",
      is_owner: false,
      status: "active",
      version: 1,
      created_at: "2026-12-01T00:00:00Z",
      can_approve: true,
    },
    {
      // An active Manager whose account cannot approve (the server says so):
      // never offered as the person who approved or agreed.
      id: id(703),
      user_id: id(803),
      email: "manager3@example.test",
      full_name: "Manager Three",
      role: "manager",
      is_owner: false,
      status: "active",
      version: 1,
      created_at: "2026-12-01T00:00:00Z",
      can_approve: false,
    },
  ],
};
const awaiting = () => setDraft(menu(), item.dosa, { state: "awaiting_approval" });
const posts = <T extends { method: string }>(seen: T[]) => seen.filter((s) => s.method === "POST");

describe("approval actions on the item form", () => {
  it("submit disabled with unsaved changes", async () => {
    const seen = renderForm(
      { [`POST ${base}/revisions/${REV}/submit`]: { status: 204 } },
      { itemId: item.dosa },
    );
    const submit = (await screen.findByRole("button", {
      name: "Submit for approval",
    })) as HTMLButtonElement;
    expect(submit.disabled).toBe(false);
    fireEvent.change(screen.getByLabelText("Description"), { target: { value: "Crisp" } });
    expect(submit.disabled).toBe(true);
    expect(screen.getByText("Save your changes before submitting.")).toBeDefined();
    fireEvent.change(screen.getByLabelText("Description"), { target: { value: "" } });
    expect(submit.disabled).toBe(false);
    fireEvent.click(submit);
    expect(await screen.findByText("Submitted for approval.")).toBeDefined();
    expect(posts(seen)[0]?.body).toEqual({ version: 1 });
  });

  it("save and approve sends the content with the draft ID and version", async () => {
    const seen = renderForm(
      {
        [SAVE]: (s) => ({
          body: {
            approval_id: id(950),
            revision: {
              revision_id: REV,
              revision_no: 1,
              version: 2,
              state: "approved",
              review_comment: null,
              content_sha256: HASH,
              content: (s.body as { content: object }).content,
              provenance: {},
            },
          },
        }),
      },
      { itemId: item.dosa, caps: APPROVER_CAPS },
    );
    fireEvent.change(await screen.findByLabelText("Description"), { target: { value: "Crisp" } });
    fireEvent.click(screen.getByRole("button", { name: "Save Changes & Approve" }));
    expect(await screen.findByText("Saved and approved.")).toBeDefined();
    expect(posts(seen)[0]?.body).toMatchObject({
      action: "save_and_approve",
      draft_id: REV,
      version: 1,
      content: { name_en: "Masala Dosa", description_en: "Crisp", offers: [] },
    });
    expect(posts(seen)[0]?.body).not.toHaveProperty("evidence");
  });

  it("a user who cannot approve sees Save as Draft and Submit only", async () => {
    renderForm({}, { itemId: item.dosa });
    await screen.findByRole("button", { name: "Save as Draft" });
    expect(screen.queryByRole("button", { name: "Save Changes & Approve" })).toBeNull();
  });

  it("evidence fields appear for a dietary change on own approval", async () => {
    const m = setApproved(menu(), item.dosa, {});
    const seen = renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [`POST ${adminBase}/items/${item.dosa}/revisions`]: problem(409, "not_own_edit"),
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "restaurants.own_edit.approve"],
        menuBody: m,
      },
    );
    fireEvent.change(await screen.findByLabelText("Description"), { target: { value: "Crisp" } });
    expect(screen.queryByLabelText("How it was agreed")).toBeNull();
    fireEvent.click(screen.getByLabelText("None, confirmed by the restaurant"));
    expect(await screen.findByLabelText("How it was agreed")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Save Changes & Approve" }));
    // Empty evidence is refused on the form; nothing is sent.
    expect(await screen.findAllByText("Fill in this field.")).not.toHaveLength(0);
    expect(posts(seen)).toHaveLength(0);
  });

  it("own approval of a dietary change sends the evidence", async () => {
    const m = setApproved(menu(), item.dosa, {});
    const seen = renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [`POST ${adminBase}/items/${item.dosa}/revisions`]: problem(409, "not_own_edit"),
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "restaurants.own_edit.approve"],
        menuBody: m,
      },
    );
    fireEvent.click(await screen.findByLabelText("None, confirmed by the restaurant"));
    fireEvent.change(await screen.findByLabelText("How it was agreed"), {
      target: { value: "phone" },
    });
    await screen.findByRole("option", { name: "Owner One (owner@example.test)" });
    fireEvent.change(screen.getByLabelText("Who agreed"), { target: { value: id(801) } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Agreed by phone" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save Changes & Approve" }));
    expect(
      await screen.findByText(
        "Only your own edit, with no other editor, can be approved this way.",
      ),
    ).toBeDefined();
    expect(posts(seen)[0]?.body).toMatchObject({
      action: "save_and_approve",
      evidence: {
        method: "phone",
        agreed_by_user_id: id(801),
        agreed_at: "2026-12-20T05:00:00Z",
        note: "Agreed by phone",
      },
    });
  });

  it("a restaurant approver never sees evidence fields", async () => {
    renderForm({}, { itemId: item.dosa, caps: APPROVER_CAPS });
    fireEvent.click(await screen.findByLabelText("None, confirmed by the restaurant"));
    expect(screen.queryByLabelText("How it was agreed")).toBeNull();
  });

  it("changing Jain-friendly without the dietary permission disables approval", async () => {
    renderForm({}, { itemId: item.dosa, caps: [...OWNER_CAPS, "content.approve"] });
    fireEvent.click(await screen.findByLabelText("Jain-friendly"));
    expect(
      (screen.getByRole("button", { name: "Save Changes & Approve" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
    expect(
      screen.getByText(
        "Changing Jain-friendly or Vegan needs the permission to set dietary attributes.",
      ),
    ).toBeDefined();
  });

  it("locked revision shows actions, not the form", async () => {
    renderForm({}, { itemId: item.dosa, caps: APPROVER_CAPS, menuBody: awaiting() });
    expect(await screen.findByRole("button", { name: "Approve" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Request changes" })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save as Draft" })).toBeNull();
    expect(screen.queryByLabelText("Description")).toBeNull();
    expect(screen.getByText("Masala Dosa")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Withdraw" })).toBeNull();
  });

  it("approve names the hash that was shown and reloads", async () => {
    let reads = 0;
    const seen = renderForm(
      {
        [`POST ${base}/revisions/${REV}/approve`]: { body: { approval_id: id(950) } },
        [`GET ${base}/menu`]: () => {
          reads += 1;
          return { body: awaiting() };
        },
      },
      { itemId: item.dosa, caps: APPROVER_CAPS },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
    expect(await screen.findByText("Approved.")).toBeDefined();
    expect(posts(seen)[0]?.body).toEqual({ content_sha256: HASH });
    await waitFor(() => expect(reads).toBe(2));
  });

  it("stale hash reloads the item", async () => {
    let reads = 0;
    renderForm(
      {
        [`POST ${base}/revisions/${REV}/approve`]: problem(409, "content_changed"),
        [`GET ${base}/menu`]: () => {
          reads += 1;
          return { body: awaiting() };
        },
      },
      { itemId: item.dosa, caps: APPROVER_CAPS },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
    expect(
      await screen.findByText(
        "The content changed while you were looking at it. The latest version is shown; check it and try again.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
  });

  it("request changes needs a comment", async () => {
    const seen = renderForm(
      { [`POST ${base}/revisions/${REV}/request-changes`]: { status: 204 } },
      { itemId: item.dosa, caps: APPROVER_CAPS, menuBody: awaiting() },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Request changes" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Write a comment of 1 to 1,000 characters.")).toBeDefined();
    expect(posts(seen)).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("Comment"), { target: { value: " Add the price " } });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Changes requested.")).toBeDefined();
    expect(posts(seen)[0]?.body).toEqual({ content_sha256: HASH, comment: "Add the price" });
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
    expect(screen.getByRole("button", { name: "Save as Draft" })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Submit for approval" })).toBeNull();
  });

  it("the restaurant withdraws a draft", async () => {
    const seen = renderForm(
      { [`POST ${base}/revisions/${REV}/withdraw`]: { status: 204 } },
      { itemId: item.dosa },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Withdraw" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Withdrawn.")).toBeDefined();
    expect(posts(seen)).toHaveLength(1);
  });

  it("the team approves on behalf only with evidence, naming the hash", async () => {
    const seen = renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [`POST ${adminBase}/revisions/${REV}/approve-on-behalf`]: {
          body: { approval_id: id(950) },
        },
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "restaurants.content.approve"],
        menuBody: awaiting(),
      },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve on behalf" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect((await screen.findAllByText("Fill in this field.")).length).toBeGreaterThan(0);
    expect(posts(seen)).toHaveLength(0);
    fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "whatsapp" } });
    await screen.findByRole("option", { name: "Manager Two (manager@example.test)" });
    expect(screen.queryByRole("option", { name: /Manager Three/ })).toBeNull();
    fireEvent.change(screen.getByLabelText("Who agreed"), { target: { value: id(802) } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Agreed in the chat" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Approved.")).toBeDefined();
    expect(posts(seen)[0]?.body).toEqual({
      content_sha256: HASH,
      evidence: {
        method: "whatsapp",
        agreed_by_user_id: id(802),
        agreed_at: "2026-12-20T05:00:00Z",
        note: "Agreed in the chat",
      },
    });
  });

  it("an external approval names the approver and sends no agreed_by_user_id", async () => {
    const seen = renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [`POST ${adminBase}/revisions/${REV}/external-approvals`]: {
          body: { approval_id: id(950) },
        },
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "content.external_approval.record"],
        menuBody: awaiting(),
      },
    );
    expect(screen.queryByRole("button", { name: "Approve on behalf" })).toBeNull();
    fireEvent.click(await screen.findByRole("button", { name: "Record external approval" }));
    expect(screen.queryByLabelText("Who agreed")).toBeNull();
    await screen.findByRole("option", { name: "Owner One (owner@example.test)" });
    expect(screen.queryByRole("option", { name: /Manager Three/ })).toBeNull();
    fireEvent.change(screen.getByLabelText("Who approved"), { target: { value: id(801) } });
    fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "email" } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "Replied by email" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("External approval recorded.")).toBeDefined();
    const body = posts(seen)[0]?.body as { evidence: object };
    expect(body).toEqual({
      content_sha256: HASH,
      approver_user_id: id(801),
      evidence: { method: "email", agreed_at: "2026-12-20T05:00:00Z", note: "Replied by email" },
    });
    expect(body.evidence).not.toHaveProperty("agreed_by_user_id");
  });

  it("the team sends an item in internal review to the Owner or returns it", async () => {
    const m = () => setDraft(menu(), item.dosa, { state: "internal_review" });
    const seen = renderForm(
      {
        [`POST ${adminBase}/revisions/${REV}/send`]: { status: 204 },
        [`POST ${adminBase}/revisions/${REV}/return`]: { status: 204 },
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "content.review"],
        menuBody: m(),
      },
    );
    expect(await screen.findByRole("button", { name: "Send to Owner" })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Approve on behalf" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Return" }));
    fireEvent.change(screen.getByLabelText("Comment (optional)"), { target: { value: "Fix it" } });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("Returned to draft.")).toBeDefined();
    expect(posts(seen)[0]?.body).toEqual({ comment: "Fix it" });
  });

  it("the new buttons are named by their visible labels in Kannada", async () => {
    renderForm({}, { itemId: item.dosa, caps: APPROVER_CAPS, locale: "kn" });
    expect(await screen.findByRole("button", { name: "ಕರಡಾಗಿ ಉಳಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ಬದಲಾವಣೆಗಳನ್ನು ಉಳಿಸಿ ಮತ್ತು ಅನುಮೋದಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ಅನುಮೋದನೆಗೆ ಸಲ್ಲಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ಹಿಂಪಡೆಯಿರಿ" })).toBeDefined();
    cleanup();
    renderForm({}, { itemId: item.dosa, caps: APPROVER_CAPS, locale: "kn", menuBody: awaiting() });
    expect(await screen.findByRole("button", { name: "ಅನುಮೋದಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ಬದಲಾವಣೆ ಕೋರಿ" })).toBeDefined();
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
