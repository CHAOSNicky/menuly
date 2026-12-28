import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { MembersPanel } from "./MembersPanel";
import { membership, restA, sessionOf } from "./testkit";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

const OWNER = "00000000-0000-0000-0000-00000000c001";
const MANAGER = "00000000-0000-0000-0000-00000000c002";
const INVITED = "00000000-0000-0000-0000-00000000c003";

function member(id: string, name: string, role: string, status: "active" | "invited", version = 1) {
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
    can_approve: role !== "staff" && status === "active",
  };
}

const members = [
  member(OWNER, "Olive Owner", "owner", "active", 3),
  member(MANAGER, "Max Manager", "manager", "active", 2),
  member(INVITED, "Ivy Invited", "staff", "invited", 1),
];

const list = { body: { members } };

function panel(
  routes: Record<string, Reply | ((seen: { body: unknown }) => Reply)>,
  props: Partial<Parameters<typeof MembersPanel>[0]> = {},
  locale: Parameters<typeof renderAt>[2] = "en",
) {
  // The account's language is the one the screens show.
  const session = sessionOf({ kind: "restaurant", uiLocale: locale });
  const { client, seen } = scripted({ "GET /api/auth/session": session, ...routes });
  renderAt(
    <AuthGate app={props.api === "admin" ? "admin" : "restaurant"} client={client}>
      <MembersPanel rid={restA} api="restaurant" {...props} />
    </AuthGate>,
    "/",
    locale,
  );
  return seen;
}

const listPath = `GET /api/restaurants/${restA}/members`;

function type(label: string | RegExp, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

describe("member list", () => {
  it("members panel renders loading, empty and error states", async () => {
    // loading, then the list
    panel({ [listPath]: list });
    expect(screen.getByRole("status").textContent).toBe("Loading…");
    expect(await screen.findByText("Max Manager")).toBeDefined();
    cleanup();

    // empty
    panel({ [listPath]: { body: { members: [] } } });
    expect(await screen.findByText("There are no members yet.")).toBeDefined();
    cleanup();

    // error, then retry succeeds
    let calls = 0;
    panel({
      [listPath]: () => (++calls === 1 ? problem(500, "internal") : list),
    });
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("The members could not be loaded.");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Max Manager")).toBeDefined();
  });

  it("members panel shows the Owner without change or remove controls", async () => {
    panel({ [listPath]: list });
    const ownerRow = (await screen.findByText("Olive Owner")).closest("tr");
    expect(ownerRow).not.toBeNull();
    const row = within(ownerRow as HTMLElement);
    expect(row.getByText("Owner")).toBeDefined();
    expect(row.queryByRole("combobox")).toBeNull();
    expect(row.queryByRole("button")).toBeNull();
    // Other members have both.
    const managerRow = within(
      (await screen.findByText("Max Manager")).closest("tr") as HTMLElement,
    );
    expect(managerRow.getByRole("combobox")).toBeDefined();
    expect(managerRow.getByRole("button", { name: "Remove" })).toBeDefined();
  });

  it("an invited member is listed under the typed name with the Invited status", async () => {
    panel({ [listPath]: list });
    const row = within((await screen.findByText("Ivy Invited")).closest("tr") as HTMLElement);
    expect(row.getByText("Invited")).toBeDefined();
  });

  it("uses the admin endpoints for the admin api", async () => {
    const seen = panel({ [`GET /api/admin/restaurants/${restA}/members`]: list }, { api: "admin" });
    expect(await screen.findByText("Max Manager")).toBeDefined();
    expect(seen.some((s) => s.path === `/api/admin/restaurants/${restA}/members`)).toBe(true);
  });
});

describe("changes", () => {
  it("changes a role with the member's version and reloads on a conflict", async () => {
    let patched: unknown;
    let conflict = true;
    const seen = panel({
      [listPath]: list,
      [`PATCH /api/restaurants/${restA}/members/m-${MANAGER}`]: (s) => {
        patched = s.body;
        return conflict
          ? problem(409, "version_conflict")
          : { body: { id: `m-${MANAGER}`, role: "staff", version: 3 } };
      },
    });
    const row = within((await screen.findByText("Max Manager")).closest("tr") as HTMLElement);
    fireEvent.change(row.getByRole("combobox"), { target: { value: "staff" } });
    expect(
      await screen.findByText(
        "Someone else changed this member. The list was reloaded; try again.",
      ),
    ).toBeDefined();
    expect(patched).toEqual({ role: "staff", version: 2 });
    // The list was read again after the conflict.
    await waitFor(() =>
      expect(seen.filter((s) => s.method === "GET" && s.path.endsWith("/members")).length).toBe(2),
    );
    conflict = false;
  });

  it("removes a member only after a confirmation", async () => {
    const seen = panel({
      [listPath]: list,
      [`DELETE /api/restaurants/${restA}/members/m-${MANAGER}`]: { status: 204 },
    });
    const row = within((await screen.findByText("Max Manager")).closest("tr") as HTMLElement);
    fireEvent.click(row.getByRole("button", { name: "Remove" }));
    expect(screen.getByText(/Remove this member from the restaurant: Max Manager\?/)).toBeDefined();
    expect(seen.some((s) => s.method === "DELETE")).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(seen.some((s) => s.method === "DELETE")).toBe(false);
    fireEvent.click(
      within((await screen.findByText("Max Manager")).closest("tr") as HTMLElement).getByRole(
        "button",
        { name: "Remove" },
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: "Yes, remove" }));
    await waitFor(() => expect(seen.some((s) => s.method === "DELETE")).toBe(true));
  });

  it("only the admin panel ends a pending Owner invitation, never an active Owner", async () => {
    const PENDING = "00000000-0000-0000-0000-00000000c004";
    const withPending = {
      body: { members: [...members, member(PENDING, "Penny Pending", "owner", "invited")] },
    };
    const adminList = `GET /api/admin/restaurants/${restA}/members`;
    const seen = panel(
      {
        [adminList]: withPending,
        [`DELETE /api/admin/restaurants/${restA}/members/m-${PENDING}`]: { status: 204 },
      },
      { api: "admin" },
    );
    const ownerRow = within((await screen.findByText("Olive Owner")).closest("tr") as HTMLElement);
    expect(ownerRow.queryByRole("button")).toBeNull();
    const pendingRow = within(screen.getByText("Penny Pending").closest("tr") as HTMLElement);
    expect(pendingRow.queryByRole("combobox")).toBeNull();
    fireEvent.click(pendingRow.getByRole("button", { name: "Remove" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, remove" }));
    await waitFor(() =>
      expect(
        seen.some(
          (s) =>
            s.method === "DELETE" &&
            s.path === `/api/admin/restaurants/${restA}/members/m-${PENDING}`,
        ),
      ).toBe(true),
    );
    cleanup();

    panel({ [listPath]: withPending });
    const restaurantRow = within(
      (await screen.findByText("Penny Pending")).closest("tr") as HTMLElement,
    );
    expect(restaurantRow.queryByRole("button")).toBeNull();
  });

  it("shows a refused change of the Owner by its code", async () => {
    panel({
      [listPath]: list,
      [`DELETE /api/restaurants/${restA}/members/m-${MANAGER}`]: problem(403, "owner_protected"),
    });
    const row = within((await screen.findByText("Max Manager")).closest("tr") as HTMLElement);
    fireEvent.click(row.getByRole("button", { name: "Remove" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, remove" }));
    expect(await screen.findByText("The Owner cannot be changed or removed here.")).toBeDefined();
  });
});

describe("invitation", () => {
  const post = `POST /api/restaurants/${restA}/members`;

  it("invite errors map by field", async () => {
    const seen = panel({
      [listPath]: list,
      [post]: problem(409, "already_member"),
    });
    await screen.findByText("Max Manager");
    // Client-side: an empty form marks both fields and sends nothing.
    fireEvent.click(screen.getByRole("button", { name: "Send invitation" }));
    const email = screen.getByLabelText("Email address");
    const name = screen.getByLabelText("Full name");
    expect(email.getAttribute("aria-invalid")).toBe("true");
    expect(name.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText("Enter a valid email address.")).toBeDefined();
    expect(screen.getByText("Enter a name of up to 120 characters.")).toBeDefined();
    expect(seen.some((s) => s.method === "POST")).toBe(false);
    // The server's already_member lands on the email field.
    type("Email address", "max.manager@example.test");
    type("Full name", "Max Manager");
    fireEvent.click(screen.getByRole("button", { name: "Send invitation" }));
    await waitFor(() =>
      expect(screen.getByLabelText("Email address").getAttribute("aria-invalid")).toBe("true"),
    );
    expect(screen.getByText("This person is already a member.")).toBeDefined();
    expect(screen.getByLabelText("Full name").getAttribute("aria-invalid")).not.toBe("true");
    // Describing text is tied to the field.
    const describedBy =
      screen.getByLabelText("Email address").getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(describedBy.split(" ").pop() ?? "")?.textContent).toBe(
      "This person is already a member.",
    );
  });

  it("sends the invitation and confirms it", async () => {
    let body: unknown;
    panel({
      [listPath]: list,
      [post]: (s) => {
        body = s.body;
        return {
          status: 201,
          body: {
            membership_id: "m",
            user_id: "u",
            invitation_id: "i",
            expires_at: "2026-02-01T00:00:00Z",
          },
        };
      },
    });
    await screen.findByText("Max Manager");
    type("Email address", "  new.person@example.test ");
    type("Full name", "New Person");
    fireEvent.change(screen.getByLabelText("Role"), { target: { value: "staff" } });
    fireEvent.click(screen.getByRole("button", { name: "Send invitation" }));
    expect(await screen.findByText("Invitation sent. The link works for 7 days.")).toBeDefined();
    expect(body).toEqual({
      email: "new.person@example.test",
      full_name: "New Person",
      role: "staff",
      ui_locale: "en",
    });
    expect((screen.getByLabelText("Email address") as HTMLInputElement).value).toBe("");
  });

  it("the form starts with the inviter's language and sends the picked one", async () => {
    let body: unknown;
    panel(
      {
        [listPath]: list,
        [post]: (s) => {
          body = s.body;
          return problem(400, "invalid_request");
        },
      },
      {},
      "hi",
    );
    await screen.findByText("Max Manager");
    const language = screen.getByRole<HTMLSelectElement>("combobox", { name: "ईमेल की भाषा" });
    expect(language.value).toBe("hi");
    expect([...language.options].map((o) => o.value)).toEqual(["en", "kn", "hi", "ta"]);
    fireEvent.change(language, { target: { value: "ta" } });
    type("ईमेल पता", "cook@example.test");
    type("पूरा नाम", "New Cook");
    fireEvent.click(screen.getByRole("button", { name: "निमंत्रण भेजें" }));
    await waitFor(() => expect(body).toMatchObject({ ui_locale: "ta" }));
  });

  it("shows a refused request as one form message", async () => {
    panel({ [listPath]: list, [post]: problem(400, "invalid_request") });
    await screen.findByText("Max Manager");
    type("Email address", "new.person@example.test");
    type("Full name", "New Person");
    fireEvent.click(screen.getByRole("button", { name: "Send invitation" }));
    expect(
      await screen.findByText("The details are not valid. Check them and try again."),
    ).toBeDefined();
  });
});

describe("ownership transfer", () => {
  const path = `POST /api/admin/restaurants/${restA}/ownership-transfer`;
  const adminList = `GET /api/admin/restaurants/${restA}/members`;

  it("is offered only with canTransfer, to an active member, with evidence", async () => {
    panel({ [adminList]: list }, { api: "admin" });
    await screen.findByText("Max Manager");
    expect(screen.queryByRole("heading", { name: "Transfer ownership" })).toBeNull();
    cleanup();

    let body: unknown;
    panel(
      {
        [adminList]: list,
        [path]: (s) => {
          body = s.body;
          return { body: { restaurant_id: restA, owner_user_id: MANAGER } };
        },
      },
      { api: "admin", canTransfer: true },
    );
    await screen.findByRole("heading", { name: "Transfer ownership" });
    const choices = within(screen.getByLabelText("New Owner"))
      .getAllByRole("option")
      .map((o) => o.textContent);
    // Only active members who are not the Owner; the invited one is not offered.
    expect(choices.some((c) => c?.includes("Max Manager"))).toBe(true);
    expect(choices.some((c) => c?.includes("Ivy Invited"))).toBe(false);
    expect(choices.some((c) => c?.includes("Olive Owner"))).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Transfer ownership" }));
    expect(screen.getByText("Choose the new Owner.")).toBeDefined();
    fireEvent.change(screen.getByLabelText("New Owner"), { target: { value: MANAGER } });
    fireEvent.click(screen.getByRole("button", { name: "Transfer ownership" }));
    expect(screen.getByText("Enter the evidence (1 to 2,000 characters).")).toBeDefined();
    type("Evidence of the restaurant's agreement", "x".repeat(2001));
    fireEvent.click(screen.getByRole("button", { name: "Transfer ownership" }));
    expect(screen.getByText("Enter the evidence (1 to 2,000 characters).")).toBeDefined();
    type(
      "Evidence of the restaurant's agreement",
      "Owner agreed by phone on the call of 2026-01-02",
    );
    fireEvent.click(screen.getByRole("button", { name: "Transfer ownership" }));
    // A confirmation step names the new Owner.
    expect(screen.getByText(/Make this member the Owner: Max Manager\?/)).toBeDefined();
    expect(body).toBeUndefined();
    fireEvent.click(screen.getByRole("button", { name: "Yes, transfer" }));
    expect(await screen.findByText("Ownership transferred.")).toBeDefined();
    // The Owner's membership version is sent (3 in the list).
    expect(body).toEqual({
      new_owner_user_id: MANAGER,
      evidence: "Owner agreed by phone on the call of 2026-01-02",
      version: 3,
    });
  });

  it("maps a refused transfer by its code", async () => {
    panel(
      { [adminList]: list, [path]: problem(409, "not_active_member") },
      { api: "admin", canTransfer: true },
    );
    await screen.findByRole("heading", { name: "Transfer ownership" });
    fireEvent.change(screen.getByLabelText("New Owner"), { target: { value: MANAGER } });
    type("Evidence of the restaurant's agreement", "agreed");
    fireEvent.click(screen.getByRole("button", { name: "Transfer ownership" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, transfer" }));
    expect(await screen.findByText("The new Owner must be an active member.")).toBeDefined();
  });

  it("the table scrolls inside a named region that takes keyboard focus", async () => {
    panel({ "GET /api/restaurants/00000000-0000-0000-0000-0000000000a1/members": list });
    const region = await screen.findByRole("region", { name: "Members table" });
    expect(region.getAttribute("tabindex")).toBe("0");
    expect(within(region).getByRole("table")).toBeDefined();
  });
});

describe("Counter access", () => {
  const staff = member("00000000-0000-0000-0000-00000000c004", "Sam Staff", "staff", "active");
  const counterPath = `/api/restaurants/${restA}/counter-access`;

  it("shows Counter access on Staff rows only, and changes it", async () => {
    const session = sessionOf({
      kind: "restaurant",
      memberships: [
        membership(restA, "Test Cafe", ["members.manage", "members.counter_access.manage"]),
      ],
    });
    const { client, seen } = scripted({
      "GET /api/auth/session": session,
      [listPath]: { body: { members: [...members, staff] } },
      [`GET ${counterPath}`]: { body: { members: [{ id: staff.id, is_on: false }] } },
      [`PUT ${counterPath}/${staff.id}`]: { body: { id: staff.id, is_on: true } },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <MembersPanel rid={restA} api="restaurant" />
      </AuthGate>,
      "/",
    );
    const box = await screen.findByRole<HTMLInputElement>("checkbox", {
      name: "Counter access for Sam Staff",
    });
    // Only the one active Staff member the server listed; no Owner or Manager.
    expect(screen.getAllByRole("checkbox")).toHaveLength(1);
    expect(box.checked).toBe(false);
    fireEvent.click(box);
    // It shows the tap at once, before the server answers.
    expect(box.checked).toBe(true);
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({ is_on: true, from: false });
  });

  it("says so when Counter access cannot be loaded, and tries again", async () => {
    const session = sessionOf({
      kind: "restaurant",
      memberships: [
        membership(restA, "Test Cafe", ["members.manage", "members.counter_access.manage"]),
      ],
    });
    let asked = 0;
    const { client } = scripted({
      "GET /api/auth/session": session,
      [listPath]: { body: { members: [...members, staff] } },
      [`GET ${counterPath}`]: () =>
        ++asked === 1
          ? problem(500, "internal")
          : { body: { members: [{ id: staff.id, is_on: true }] } },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <MembersPanel rid={restA} api="restaurant" />
      </AuthGate>,
      "/",
    );
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("Counter access could not be loaded.");
    expect(screen.queryByRole("checkbox")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    const box = await screen.findByRole<HTMLInputElement>("checkbox", {
      name: "Counter access for Sam Staff",
    });
    expect(box.checked).toBe(true);
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
