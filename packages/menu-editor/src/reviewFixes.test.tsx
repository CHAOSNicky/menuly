import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { adminBase, base, id, item, menu, OWNER_CAPS, setApproved, setDraft } from "./fixtures";
import { renderForm } from "./testForm";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const REV = id(900);
const MEMBERS = {
  members: [
    ["owner", 801, "Owner One"],
    ["manager", 802, "Manager Two"],
  ].map(([role, n, name]) => ({
    id: id(700 + Number(n) - 800),
    user_id: id(Number(n)),
    email: `${String(role)}@example.test`,
    full_name: name,
    role,
    is_owner: role === "owner",
    status: "active",
    version: 1,
    created_at: "2026-12-01T00:00:00Z",
    can_approve: true,
  })),
};
const awaiting = () => setDraft(menu(), item.dosa, { state: "awaiting_approval" });
const posts = <T extends { method: string }>(seen: T[]) => seen.filter((s) => s.method === "POST");
const OWN = ["restaurants.draft.edit", "restaurants.own_edit.approve"];
const ADMIN_POST = `POST ${adminBase}/items/${item.dosa}/revisions`;

function fillEvidence(by = true) {
  fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "phone" } });
  if (by) fireEvent.change(screen.getByLabelText("Who agreed"), { target: { value: id(801) } });
  fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
    target: { value: "2026-12-20T10:30" },
  });
  fireEvent.change(screen.getByLabelText("Note on what was agreed"), { target: { value: "ok" } });
}

describe("evidence refusals from the server", () => {
  it("an external approval of a dietary change says to approve in the app or on behalf", async () => {
    renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [`POST ${adminBase}/revisions/${REV}/external-approvals`]: problem(422, "validation", {
          evidence: "external_not_allowed_dietary",
        }),
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "content.external_approval.record"],
        menuBody: awaiting(),
      },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Record external approval" }));
    await screen.findByRole("option", { name: "Owner One (owner@example.test)" });
    fireEvent.change(screen.getByLabelText("Who approved"), { target: { value: id(801) } });
    fillEvidence(false);
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(
      await screen.findByText(
        "An external approval cannot cover a change to dietary or allergen information. Approve it in the app or on the restaurant's behalf.",
      ),
    ).toBeDefined();
    expect(screen.queryByText("This value is not valid.")).toBeNull();
  });

  it("a Save & Approve that needs evidence shows the evidence fields with the message", async () => {
    let posted = 0;
    const seen = renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [ADMIN_POST]: () => {
          posted += 1;
          return posted === 1
            ? problem(422, "validation", { evidence: "evidence_required" })
            : problem(409, "not_own_edit");
        },
      },
      { itemId: item.dosa, api: "admin", caps: OWN, menuBody: setApproved(menu(), item.dosa, {}) },
    );
    fireEvent.change(await screen.findByLabelText("Description"), { target: { value: "Crisp" } });
    expect(screen.queryByLabelText("How it was agreed")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Save Changes & Approve" }));
    expect(
      await screen.findByText(
        "Evidence of the restaurant's agreement is needed for this approval.",
      ),
    ).toBeDefined();
    await screen.findByRole("option", { name: "Owner One (owner@example.test)" });
    fillEvidence();
    fireEvent.click(screen.getByRole("button", { name: "Save Changes & Approve" }));
    await waitFor(() => expect(posts(seen)).toHaveLength(2));
    expect(posts(seen)[1]?.body).toMatchObject({ evidence: { method: "phone", note: "ok" } });
  });

  it("an approver the server refuses is named under the Who approved field", async () => {
    renderForm(
      {
        [`GET ${adminBase}/members`]: { body: MEMBERS },
        [`POST ${adminBase}/revisions/${REV}/external-approvals`]: problem(422, "validation", {
          approver_user_id: "approver_invalid",
        }),
      },
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "content.external_approval.record"],
        menuBody: awaiting(),
      },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Record external approval" }));
    await screen.findByRole("option", { name: "Owner One (owner@example.test)" });
    fireEvent.change(screen.getByLabelText("Who approved"), { target: { value: id(801) } });
    fillEvidence(false);
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    expect(
      await screen.findByText("Choose an active Owner or Manager of the restaurant."),
    ).toBeDefined();
    expect(screen.getByLabelText("Who approved").getAttribute("aria-invalid")).toBe("true");
  });

  it("the people list failing is said where the evidence fields are", async () => {
    renderForm(
      { [`GET ${adminBase}/members`]: { status: 500 } },
      { itemId: item.dosa, api: "admin", caps: OWN, menuBody: setApproved(menu(), item.dosa, {}) },
    );
    fireEvent.click(await screen.findByLabelText("None, confirmed by the restaurant"));
    expect(await screen.findByText("The restaurant's people could not be loaded.")).toBeDefined();
  });
});

describe("send to internal review", () => {
  const SEND = `POST ${adminBase}/revisions/${REV}/internal-review`;
  it("is offered to the team for a draft and sends the version", async () => {
    const seen = renderForm(
      { [SEND]: { status: 204 } },
      { itemId: item.dosa, api: "admin", caps: ["restaurants.draft.edit"] },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Send to internal review" }));
    expect(await screen.findByText("Sent to internal review.")).toBeDefined();
    expect(posts(seen)[0]?.body).toEqual({ version: 1 });
  });

  it("is disabled while the form has unsaved changes", async () => {
    renderForm({}, { itemId: item.dosa, api: "admin", caps: ["restaurants.draft.edit"] });
    const button = (await screen.findByRole("button", {
      name: "Send to internal review",
    })) as HTMLButtonElement;
    fireEvent.change(screen.getByLabelText("Description"), { target: { value: "Crisp" } });
    expect(button.disabled).toBe(true);
  });

  it("is absent in the restaurant app", async () => {
    renderForm({}, { itemId: item.dosa });
    await screen.findByRole("button", { name: "Save as Draft" });
    expect(screen.queryByRole("button", { name: "Send to internal review" })).toBeNull();
  });
});

describe("review fixes in the actions", () => {
  it("an unknown 409 code reloads the item with the version conflict message", async () => {
    let reads = 0;
    renderForm(
      {
        [`POST ${base}/revisions/${REV}/approve`]: problem(409, "something_new"),
        [`GET ${base}/menu`]: () => {
          reads += 1;
          return { body: awaiting() };
        },
      },
      {
        itemId: item.dosa,
        caps: [...OWNER_CAPS, "content.approve", "content.dietary_attributes.set"],
      },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
    expect(
      await screen.findByText(
        "Someone else saved this item. The latest version is shown; try again.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
  });

  it("approval of Jain-friendly content without the dietary permission is disabled and says why", async () => {
    const m = setDraft(menu(), item.dosa, {
      state: "awaiting_approval",
      content: { jain_friendly: true },
    });
    renderForm({}, { itemId: item.dosa, caps: [...OWNER_CAPS, "content.approve"], menuBody: m });
    expect(
      ((await screen.findByRole("button", { name: "Approve" })) as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(
      screen.getByText(
        "Changing Jain-friendly or Vegan needs the permission to set dietary attributes.",
      ),
    ).toBeDefined();
  });

  it("approval on behalf of Vegan content without the dietary permission is disabled", async () => {
    const m = setDraft(menu(), item.dosa, { state: "awaiting_approval", content: { vegan: true } });
    renderForm(
      {},
      {
        itemId: item.dosa,
        api: "admin",
        caps: ["restaurants.draft.edit", "restaurants.content.approve"],
        menuBody: m,
      },
    );
    expect(
      ((await screen.findByRole("button", { name: "Approve on behalf" })) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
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

  it("the comment error is inline on the field and Cancel clears it", async () => {
    renderForm(
      {},
      {
        itemId: item.dosa,
        caps: [...OWNER_CAPS, "content.approve", "content.dietary_attributes.set"],
        menuBody: awaiting(),
      },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Request changes" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    const field = screen.getByLabelText("Comment");
    expect(field.getAttribute("aria-invalid")).toBe("true");
    const describedBy = field.getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(describedBy)?.textContent).toBe(
      "Write a comment of 1 to 1,000 characters.",
    );
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText("Write a comment of 1 to 1,000 characters.")).toBeNull();
  });

  it("an offer retyped with the same amount is not an unsaved change", async () => {
    const m = setDraft(menu(), item.dosa, {
      content: { offers: [{ price_entry_id: id(301), amount_paise: 5000 }] },
    });
    renderForm({}, { itemId: item.dosa, menuBody: m });
    const submit = (await screen.findByRole("button", {
      name: "Submit for approval",
    })) as HTMLButtonElement;
    fireEvent.change(screen.getByLabelText("Offer price in rupees: Half"), {
      target: { value: "50.00" },
    });
    expect(submit.disabled).toBe(false);
    fireEvent.change(screen.getByLabelText("Offer price in rupees: Half"), {
      target: { value: "45" },
    });
    expect(submit.disabled).toBe(true);
  });
});

describe("Kannada names of the review buttons", () => {
  it("the team's buttons are named by their visible labels", async () => {
    renderForm(
      {},
      {
        itemId: item.dosa,
        api: "admin",
        locale: "kn",
        caps: [
          "restaurants.draft.edit",
          "restaurants.content.approve",
          "content.external_approval.record",
        ],
        menuBody: awaiting(),
      },
    );
    expect(await screen.findByRole("button", { name: "ಪರವಾಗಿ ಅನುಮೋದಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ಪರವಾಗಿ ಬದಲಾವಣೆ ಕೋರಿ" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "ಹೊರಗಿನ ಅನುಮೋದನೆ ದಾಖಲಿಸಿ" }));
    expect(screen.getByRole("button", { name: "ಖಚಿತಪಡಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ರದ್ದುಮಾಡಿ" })).toBeDefined();
  });

  it("Send to Owner and Return are named by their visible labels", async () => {
    renderForm(
      {},
      {
        itemId: item.dosa,
        api: "admin",
        locale: "kn",
        caps: ["restaurants.draft.edit", "content.review"],
        menuBody: setDraft(menu(), item.dosa, { state: "internal_review" }),
      },
    );
    expect(await screen.findByRole("button", { name: "ಮಾಲೀಕರಿಗೆ ಕಳುಹಿಸಿ" })).toBeDefined();
    expect(screen.getByRole("button", { name: "ಹಿಂದಿರುಗಿಸಿ" })).toBeDefined();
  });

  it("Send to internal review is named by its visible label", async () => {
    renderForm(
      {},
      { itemId: item.dosa, api: "admin", locale: "kn", caps: ["restaurants.draft.edit"] },
    );
    expect(await screen.findByRole("button", { name: "ಆಂತರಿಕ ಪರಿಶೀಲನೆಗೆ ಕಳುಹಿಸಿ" })).toBeDefined();
  });
});
