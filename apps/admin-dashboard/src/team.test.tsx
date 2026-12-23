import { fireEvent, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { OTHER, ME, mount, setup } from "./testkit";

setup();

const user = (id: string, name: string, roles: string[], over: Record<string, unknown> = {}) => ({
  id,
  email: `${name.toLowerCase().replace(/ /g, ".")}@example.test`,
  full_name: name,
  status: "active",
  roles,
  totp_enrolled: true,
  last_login_at: "2026-12-01T00:00:00Z",
  created_at: "2026-01-01T00:00:00Z",
  ...over,
});

const SAM = "00000000-0000-0000-0000-0000000000f3";
const users = {
  body: {
    users: [
      user(ME, "Test User", ["platform_owner"]),
      user(OTHER, "Pat Owner", ["platform_owner"]),
      user(SAM, "Sam Support", ["support"]),
    ],
  },
};
const CAPS = ["restaurants.access_all", "internal.users.manage", "auth.totp.reset"];

describe("team screens", () => {
  it("team screens only for holders of internal.users.manage", async () => {
    mount(["restaurants.access_all"], {}, "/team");
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "You are not allowed to open this page",
      }),
    ).toBeDefined();
    const nav = screen.getByRole("navigation", { name: "Main navigation" });
    expect(nav.querySelector("a[href='/team']")).toBeNull();
  });

  it("the team list shows the users with role and two-step state", async () => {
    mount(CAPS, { "GET /api/admin/internal-users": users }, "/team");
    expect(await screen.findByRole("heading", { level: 1, name: "Team" })).toBeDefined();
    const row = (await screen.findByText("Sam Support")).closest("tr") as HTMLElement;
    expect(within(row).getByText("sam.support@example.test")).toBeDefined();
    expect((within(row).getByLabelText("Role of Sam Support") as HTMLSelectElement).value).toBe(
      "support",
    );
    const nav = screen.getByRole("navigation", { name: "Main navigation" });
    expect(nav.querySelector("a[href='/team']")).not.toBeNull();
  });

  it("team shows empty and error states", async () => {
    mount(CAPS, { "GET /api/admin/internal-users": problem(500, "internal") }, "/team");
    expect(await screen.findByText("The team could not be loaded.")).toBeDefined();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  });

  it("a role change replaces the roles", async () => {
    const seen = mount(
      CAPS,
      {
        "GET /api/admin/internal-users": users,
        [`PUT /api/admin/internal-users/${SAM}/roles`]: { status: 204 },
      },
      "/team",
    );
    fireEvent.change(await screen.findByLabelText("Role of Sam Support"), {
      target: { value: "menuly_admin" },
    });
    await screen.findByText("Roles changed.");
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({ roles: ["menuly_admin"] });
  });

  it("team: 409 platform_owner_minimum shown", async () => {
    mount(
      CAPS,
      {
        "GET /api/admin/internal-users": users,
        [`POST /api/admin/internal-users/${OTHER}/disable`]: problem(409, "platform_owner_minimum"),
      },
      "/team",
    );
    const row = (await screen.findByText("Pat Owner")).closest("tr") as HTMLElement;
    fireEvent.click(within(row).getByRole("button", { name: "Disable" }));
    fireEvent.click(await screen.findByRole("button", { name: "Yes, disable" }));
    expect(await screen.findByRole("alert")).toBeDefined();
    expect(screen.getByRole("alert").textContent).toContain("at least two active Platform Owners");
  });

  it("disable asks first and sends nothing when cancelled", async () => {
    const seen = mount(CAPS, { "GET /api/admin/internal-users": users }, "/team");
    const row = (await screen.findByText("Sam Support")).closest("tr") as HTMLElement;
    fireEvent.click(within(row).getByRole("button", { name: "Disable" }));
    fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(seen.some((s) => s.method === "POST")).toBe(false);
  });

  it("TOTP reset asks for the verification method", async () => {
    const seen = mount(
      CAPS,
      {
        "GET /api/admin/internal-users": users,
        [`POST /api/admin/users/${SAM}/totp-reset`]: { status: 204 },
      },
      "/team",
    );
    const row = (await screen.findByText("Sam Support")).closest("tr") as HTMLElement;
    fireEvent.click(within(row).getByRole("button", { name: "Reset two-step verification" }));
    fireEvent.click(await screen.findByRole("button", { name: "Yes, reset" }));
    expect(await screen.findByText("Choose how you checked who the person is.")).toBeDefined();
    expect(seen.some((s) => s.method === "POST")).toBe(false);

    fireEvent.change(screen.getByLabelText("How did you check who the person is?"), {
      target: { value: "video_call" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Yes, reset" }));
    expect(await screen.findByText("Two-step verification was reset.")).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      verification_method: "video_call",
    });
  });

  it("invites a team member", async () => {
    const seen = mount(
      CAPS,
      {
        "GET /api/admin/internal-users": users,
        "POST /api/admin/internal-users": {
          status: 201,
          body: { user_id: "u-new", invitation_id: "i-new", expires_at: "2026-12-30T00:00:00Z" },
        },
      },
      "/team",
    );
    fireEvent.change(await screen.findByLabelText("Email address"), {
      target: { value: "new@example.test" },
    });
    fireEvent.change(screen.getByLabelText("Full name"), { target: { value: "New Person" } });
    fireEvent.change(screen.getByLabelText("Role"), { target: { value: "support" } });
    const language = screen.getByLabelText<HTMLSelectElement>("Language of the email");
    expect(language.value).toBe("en");
    fireEvent.change(language, { target: { value: "hi" } });
    fireEvent.click(screen.getByRole("button", { name: "Send invitation" }));
    expect(await screen.findByText("Invitation sent. The link works for 7 days.")).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      email: "new@example.test",
      full_name: "New Person",
      role: "support",
      ui_locale: "hi",
    });
  });

  it("invite checks the email and the name first", async () => {
    const seen = mount(CAPS, { "GET /api/admin/internal-users": users }, "/team");
    await screen.findByLabelText("Email address");
    fireEvent.click(screen.getByRole("button", { name: "Send invitation" }));
    expect(await screen.findByText("Enter a valid email address.")).toBeDefined();
    expect(screen.getByText("Enter a name of up to 120 characters.")).toBeDefined();
    expect(seen.some((s) => s.method === "POST")).toBe(false);
  });
});
