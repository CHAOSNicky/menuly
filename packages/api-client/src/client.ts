import createOpenAPIClient from "openapi-fetch";
import type { Client } from "openapi-fetch";
import type { paths } from "./schema";

export type { paths, components } from "./schema";

// The contract lists X-Menuly-CSRF as a required header of every unsafe operation;
// the client adds it, so callers do not pass it.
type CsrfOptional<H> = H extends { "X-Menuly-CSRF": string }
  ? Omit<H, "X-Menuly-CSRF"> & { "X-Menuly-CSRF"?: string }
  : H;
type OperationWithoutCsrf<O> = O extends { parameters: infer P }
  ? Omit<O, "parameters"> & {
      parameters: Omit<P, "header"> & {
        header?: P extends { header: infer H } ? CsrfOptional<H> : never;
      };
    }
  : O;
type PathsWithoutCsrf<T> = {
  [P in keyof T]: {
    [M in keyof T[P]]: M extends "parameters" ? T[P][M] : OperationWithoutCsrf<T[P][M]>;
  };
};
export type ApiPaths = PathsWithoutCsrf<paths>;
export type ApiClient = Client<ApiPaths>;

const unsafeMethods = new Set(["POST", "PUT", "PATCH", "DELETE"]);

export interface ClientOptions {
  baseUrl?: string;
  fetch?: typeof globalThis.fetch;
}

// createClient returns a typed client for the Menuly API. Unsafe methods carry
// X-Menuly-CSRF: the csrf_token of the latest response that held one (login, the
// second-factor endpoints, GET /api/auth/session), or "1" before a session exists
// (the pre-session endpoints accept that value). The token never goes into a URL.
export function createClient(options: ClientOptions = {}): ApiClient {
  let csrfToken = "1";
  const client = createOpenAPIClient<ApiPaths>({
    baseUrl: options.baseUrl ?? "",
    credentials: "same-origin",
    ...(options.fetch ? { fetch: options.fetch } : {}),
  });
  client.use({
    onRequest({ request }) {
      if (unsafeMethods.has(request.method.toUpperCase())) {
        request.headers.set("X-Menuly-CSRF", csrfToken);
      }
      return request;
    },
    async onResponse({ request, response }) {
      // The session is gone (logout, or a 401 "unauthenticated" problem): the next
      // pre-session request must carry "1" again. Other 401s (invalid_credentials,
      // invalid_code, mfa_required) leave a live session, so its token stays.
      const loggedOut =
        response.ok &&
        request.method.toUpperCase() === "POST" &&
        new URL(request.url).pathname === "/api/auth/logout";
      if (loggedOut) {
        csrfToken = "1";
        return undefined;
      }
      if (!response.headers.get("Content-Type")?.includes("json")) return undefined;
      try {
        const body: unknown = await response.clone().json();
        if (
          response.status === 401 &&
          typeof body === "object" &&
          body !== null &&
          "code" in body &&
          body.code === "unauthenticated"
        ) {
          csrfToken = "1";
          return undefined;
        }
        if (typeof body === "object" && body !== null && "csrf_token" in body) {
          const token = body.csrf_token;
          if (typeof token === "string" && token !== "") csrfToken = token;
        }
      } catch {
        // A body that is not JSON carries no token.
      }
      return undefined;
    },
  });
  return client;
}
