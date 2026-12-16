import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it } from "vitest";
import { DashboardApp } from "@menuly/dashboard-shell";
import { LocaleProvider } from "@menuly/i18n";
import { createClient } from "@menuly/api-client";
import { routes } from "./routes";

afterEach(cleanup);

describe("restaurant dashboard routes", () => {
  it("shows the start page to a signed-in restaurant user", async () => {
    const client = createClient({
      baseUrl: "https://app.menuly.localhost",
      fetch: (async () =>
        new Response(
          JSON.stringify({
            user: {
              id: "00000000-0000-0000-0000-000000000001",
              full_name: "Test User",
              email: "owner@example.test",
              kind: "restaurant",
              ui_locale: "en",
            },
            mfa: "none",
            totp_enrolled: true,
            csrf_token: "CHANGE_ME_token",
            memberships: [],
            internal_roles: [],
            internal_capabilities: [],
          }),
          { headers: { "Content-Type": "application/json" } },
        )) as unknown as typeof globalThis.fetch,
    });
    render(
      <LocaleProvider locale="en">
        <MemoryRouter>
          <DashboardApp app="restaurant" routes={routes} client={client} />
        </MemoryRouter>
      </LocaleProvider>,
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: "Restaurant dashboard" }),
    ).toBeDefined();
  });
});
