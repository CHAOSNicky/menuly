import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@menuly/api-client";
import { LocaleProvider } from "@menuly/i18n";
import { App } from "./App";

const session = {
  user: {
    id: "00000000-0000-0000-0000-000000000001",
    full_name: "Test User",
    email: "owner@example.test",
    kind: "restaurant",
    ui_locale: "en",
  },
  mfa: "none",
  csrf_token: "CHANGE_ME_token",
  memberships: [],
  internal_roles: [],
  internal_capabilities: [],
};

describe("App", () => {
  it("shows the placeholder home to a signed-in user", async () => {
    const client = createClient({
      baseUrl: "https://restaurant.menuly.localhost",
      fetch: (async () =>
        new Response(JSON.stringify(session), {
          headers: { "Content-Type": "application/json" },
        })) as unknown as typeof globalThis.fetch,
    });
    render(
      <LocaleProvider locale="en">
        <MemoryRouter>
          <App client={client} />
        </MemoryRouter>
      </LocaleProvider>,
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: "Restaurant dashboard" }),
    ).toBeDefined();
  });
});
