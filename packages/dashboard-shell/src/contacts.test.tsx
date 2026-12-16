import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { ContactsForm } from "./ContactsForm";
import { restA, sessionOf } from "./testkit";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

const profile = (over: Record<string, unknown> = {}) => ({
  phone: null,
  whatsapp: null,
  email: null,
  address_line1: null,
  address_line2: null,
  locality: null,
  city: "Bengaluru",
  pincode: null,
  maps_url: null,
  version: 0,
  ...over,
});

function form(
  routes: Record<string, Reply | ((seen: { body: unknown }) => Reply)>,
  props: Partial<Parameters<typeof ContactsForm>[0]> = {},
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({ kind: "restaurant" }),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <ContactsForm rid={restA} api="restaurant" canEdit {...props} />
    </AuthGate>,
    "/",
  );
  return seen;
}

describe("contacts form", () => {
  it("contacts form adds +91 and shows field errors", async () => {
    let attempt = 0;
    const seen = form({
      "GET /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": { body: profile() },
      "PUT /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": () => {
        attempt += 1;
        return attempt === 1
          ? problem(422, "validation", { phone: "invalid", pincode: "invalid" })
          : { body: { version: 1 } };
      },
    });
    fireEvent.change(await screen.findByLabelText("Phone"), { target: { value: "98765 43210" } });
    fireEvent.change(screen.getByLabelText("Pincode"), { target: { value: "0123" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(
      await screen.findByText("Enter a 10-digit Indian mobile number starting with 6 to 9."),
    ).toBeDefined();
    expect(screen.getByText("Enter a 6-digit pincode that does not start with 0.")).toBeDefined();
    const put = seen.filter((s) => s.method === "PUT");
    expect(put[0]?.body).toMatchObject({ phone: "+919876543210", version: 0 });
    expect(put[0]?.csrf).toBe("CHANGE_ME_token");

    fireEvent.change(screen.getByLabelText("Pincode"), { target: { value: "560001" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Contact details saved.")).toBeDefined();
    expect(seen.filter((s) => s.method === "PUT")[1]?.body).toMatchObject({
      phone: "+919876543210",
      pincode: "560001",
    });
  });

  it("an already prefixed number is not prefixed twice", async () => {
    const seen = form({
      "GET /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": {
        body: profile({ phone: "+919876543210", version: 4 }),
      },
      "PUT /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": {
        body: { version: 5 },
      },
    });
    const phone = (await screen.findByLabelText("Phone")) as HTMLInputElement;
    expect(phone.value).toBe("9876543210");
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Contact details saved.");
    expect(seen.find((s) => s.method === "PUT")?.body).toMatchObject({
      phone: "+919876543210",
      version: 4,
    });
  });

  it("a stale version asks for a reload", async () => {
    form({
      "GET /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": { body: profile() },
      "PUT /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": problem(
        409,
        "version_conflict",
      ),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toBeDefined();
    expect(screen.getByRole("alert").textContent).toContain("changed by someone else");
  });

  it("the team uses the admin endpoints", async () => {
    const seen = form(
      {
        "GET /api/admin/restaurants/00000000-0000-0000-0000-0000000000a1/profile": {
          body: profile({ email: "cafe@example.test", version: 2 }),
        },
      },
      { api: "admin" },
    );
    expect(((await screen.findByLabelText("Email")) as HTMLInputElement).value).toBe(
      "cafe@example.test",
    );
    expect(seen.some((s) => s.path.startsWith("/api/admin/restaurants/"))).toBe(true);
  });

  it("without the capability the details are read-only", async () => {
    form(
      {
        "GET /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": {
          body: profile({ phone: "+919876543210", version: 1 }),
        },
      },
      { canEdit: false },
    );
    expect(await screen.findByText("+91 98765 43210")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    expect(screen.queryByLabelText("Phone")).toBeNull();
    expect(screen.getByText(/can read these details/)).toBeDefined();
  });

  it("renders loading and error states", async () => {
    form({
      "GET /api/restaurants/00000000-0000-0000-0000-0000000000a1/profile": problem(500, "internal"),
    });
    expect(await screen.findByText("The contact details could not be loaded.")).toBeDefined();
    await waitFor(() => expect(screen.getByRole("button", { name: "Try again" })).toBeDefined());
  });
});
