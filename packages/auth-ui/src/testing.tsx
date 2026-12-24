import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { createClient } from "@menuly/api-client";
import { LocaleProvider } from "@menuly/i18n";
import type { UILocale } from "@menuly/i18n";
import { MemoryRouter } from "react-router";

// Test helpers: a scripted fetch and a render wrapper. Values are placeholders.
interface Seen {
  method: string;
  path: string;
  search: string;
  csrf: string | null;
  changeRequest: string | null;
  body: unknown;
}
export type Reply = { status?: number; body?: unknown };
// A promise that never settles stands for a request that hangs: only an abort ends it.
type Handler = Reply | ((seen: Seen) => Reply | Promise<Reply>);

export function scripted(routes: Record<string, Handler>) {
  const seen: Seen[] = [];
  const fetch = async (input: Request) => {
    const url = new URL(input.url);
    const text = await input.clone().text();
    const entry: Seen = {
      method: input.method,
      path: url.pathname,
      search: url.search,
      csrf: input.headers.get("X-Menuly-CSRF"),
      changeRequest: input.headers.get("X-Menuly-Change-Request"),
      body: text === "" ? undefined : (JSON.parse(text) as unknown),
    };
    seen.push(entry);
    const route = routes[`${input.method} ${url.pathname}`];
    if (route === undefined) throw new Error(`unscripted request ${input.method} ${url.pathname}`);
    const reply = await Promise.race([
      typeof route === "function" ? route(entry) : route,
      new Promise<never>((_, reject) =>
        input.signal.addEventListener("abort", () => reject(new Error("aborted"))),
      ),
    ]);
    const status = reply.status ?? 200;
    if (status === 204 || status === 202) return new Response(null, { status });
    return new Response(JSON.stringify(reply.body ?? {}), {
      status,
      headers: { "Content-Type": status >= 400 ? "application/problem+json" : "application/json" },
    });
  };
  const client = createClient({
    baseUrl: "https://app.menuly.localhost",
    fetch: fetch as typeof globalThis.fetch,
  });
  return { seen, client };
}

export function problem(status: number, code: string, errors?: Record<string, string>): Reply {
  return {
    status,
    body: { type: "about:blank", title: code, status, code, ...(errors ? { errors } : {}) },
  };
}

export const user = {
  id: "00000000-0000-0000-0000-000000000001",
  full_name: "Test User",
  email: "owner@example.test",
  kind: "restaurant",
  ui_locale: "en",
};

export const signedIn: Reply = {
  body: {
    user,
    mfa: "none",
    totp_enrolled: false,
    csrf_token: "CHANGE_ME_token",
    memberships: [],
    internal_roles: [],
    internal_capabilities: [],
  },
};

export function pending(mfa: "required" | "enrolment_required"): Reply {
  return { body: { mfa, csrf_token: "CHANGE_ME_token" } };
}

// `path` may carry router state, as a redirect from another page does.
export function renderAt(
  ui: ReactNode,
  path: string | { pathname: string; state: unknown },
  locale: UILocale = "en",
) {
  return render(
    <LocaleProvider locale={locale}>
      <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
    </LocaleProvider>,
  );
}
