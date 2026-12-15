import { describe, expect, it } from "vitest";
import { createClient } from "./client";

function recorder(bodies: unknown[]) {
  const seen: Request[] = [];
  const fetch = async (input: Request) => {
    seen.push(input.clone());
    const body = bodies.shift() ?? {};
    return new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  };
  return { seen, fetch: fetch as typeof globalThis.fetch };
}

const loginBody = { email: "owner@example.test", password: "CHANGE_ME_password" };

describe("api client", () => {
  it("client adds CSRF header on POST only", async () => {
    const { seen, fetch } = recorder([
      { mfa: "none", csrf_token: "CHANGE_ME_token_1" },
      {},
      {},
      { csrf_token: "CHANGE_ME_token_2" },
      {},
    ]);
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });

    // Before any session exists an unsafe request carries "1".
    await client.POST("/api/auth/login", { body: loginBody });
    expect(seen[0]?.headers.get("X-Menuly-CSRF")).toBe("1");

    // A safe request carries no CSRF header, and the token seen in a response body
    // is then sent on unsafe methods.
    await client.GET("/api/auth/session");
    expect(seen[1]?.headers.get("X-Menuly-CSRF")).toBeNull();
    await client.POST("/api/auth/logout");
    expect(seen[2]?.headers.get("X-Menuly-CSRF")).toBe("CHANGE_ME_token_1");

    // The latest token wins.
    await client.GET("/api/auth/session");
    await client.POST("/api/auth/logout");
    expect(seen[4]?.headers.get("X-Menuly-CSRF")).toBe("CHANGE_ME_token_2");
  });

  it("takes csrf_token from a problem+json body (paused restaurant, GET /api/auth/session)", async () => {
    const seen: Request[] = [];
    const fetch = (async (input: Request) => {
      seen.push(input.clone());
      return input.method === "GET"
        ? new Response(
            JSON.stringify({
              type: "about:blank",
              title: "Forbidden",
              status: 403,
              code: "restaurant_access_closed",
              csrf_token: "CHANGE_ME_token_closed",
            }),
            { status: 403, headers: { "Content-Type": "application/problem+json" } },
          )
        : new Response(null, { status: 204 });
    }) as typeof globalThis.fetch;
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });
    await client.GET("/api/auth/session");
    await client.POST("/api/auth/logout");
    expect(seen[1]?.headers.get("X-Menuly-CSRF")).toBe("CHANGE_ME_token_closed");
  });

  it("client never sends a token in the URL", async () => {
    const { seen, fetch } = recorder([{ csrf_token: "CHANGE_ME_token_1" }, {}]);
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });
    await client.GET("/api/auth/session");
    await client.POST("/api/auth/logout");
    for (const request of seen) {
      const url = new URL(request.url);
      expect(url.search).toBe("");
      expect(url.hash).toBe("");
      expect(request.url).not.toContain("CHANGE_ME_token");
    }
  });

  it("uses same-origin credentials", async () => {
    const { seen, fetch } = recorder([{}]);
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });
    await client.GET("/api/auth/session");
    expect(seen[0]?.credentials).toBe("same-origin");
  });

  it("resets the CSRF token to 1 after logout", async () => {
    const { seen, fetch } = recorder([{ mfa: "none", csrf_token: "CHANGE_ME_token_1" }, {}, {}]);
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });
    await client.POST("/api/auth/login", { body: loginBody });
    await client.POST("/api/auth/logout");
    expect(seen[1]?.headers.get("X-Menuly-CSRF")).toBe("CHANGE_ME_token_1");
    await client.POST("/api/auth/logout");
    expect(seen[2]?.headers.get("X-Menuly-CSRF")).toBe("1");
  });

  // R28: the pre-session routes (authz.Public) take "1" even when the client holds a
  // session token, so a signed-in person can accept an invitation, complete a reset
  // or log in again; session routes take the token.
  it("sends 1 on the four pre-session routes and the token on a session route", async () => {
    const { seen, fetch } = recorder([{ csrf_token: "CHANGE_ME_token_1" }, {}, {}, {}, {}, {}]);
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });
    await client.GET("/api/auth/session");
    await client.POST("/api/auth/login", { body: loginBody });
    await client.POST("/api/auth/password-reset", { body: { email: "owner@example.test" } });
    await client.POST("/api/auth/password-reset/complete", {
      body: { token: "CHANGE_ME_t", password: "CHANGE_ME_long_password" },
    });
    await client.POST("/api/auth/invitations/accept", {
      body: { token: "CHANGE_ME_t", existing_account: true },
    });
    await client.POST("/api/auth/logout");
    const csrf = (i: number) => seen[i]?.headers.get("X-Menuly-CSRF");
    expect([csrf(1), csrf(2), csrf(3), csrf(4)]).toEqual(["1", "1", "1", "1"]);
    expect(csrf(5)).toBe("CHANGE_ME_token_1");
  });

  async function afterProblem(code: string): Promise<string | null> {
    const seen: Request[] = [];
    const json = (status: number, body: unknown) =>
      new Response(JSON.stringify(body), {
        status,
        headers: {
          "Content-Type": status === 200 ? "application/json" : "application/problem+json",
        },
      });
    const responses = [
      json(200, { csrf_token: "CHANGE_ME_token_1" }),
      json(401, { type: "about:blank", title: "Unauthorized", status: 401, code }),
      json(200, {}),
    ];
    const fetch = (async (input: Request) => {
      seen.push(input.clone());
      return responses.shift() as Response;
    }) as typeof globalThis.fetch;
    const client = createClient({ baseUrl: "https://app.menuly.localhost", fetch });
    await client.GET("/api/auth/session");
    await client.POST("/api/auth/logout");
    // A session route (login always sends "1", R28) shows which token is held.
    await client.POST("/api/auth/logout");
    return seen[2]?.headers.get("X-Menuly-CSRF") ?? null;
  }

  it("resets the CSRF token to 1 on a 401 unauthenticated problem", async () => {
    expect(await afterProblem("unauthenticated")).toBe("1");
  });

  it("keeps the CSRF token on a 401 that leaves the session live", async () => {
    for (const code of ["invalid_credentials", "invalid_code", "mfa_required"]) {
      expect(await afterProblem(code)).toBe("CHANGE_ME_token_1");
    }
  });
});
