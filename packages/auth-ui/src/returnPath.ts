// The page a visitor asked for before login. It travels in router state only (never in
// the address, never to the server) and is checked again where it is used.

export const AUTH_PATHS = new Set(["/login", "/totp", "/totp/enrol", "/reset", "/invite"]);
const MAX_LENGTH = 2048;
const BASE = "https://return-path.invalid";
// Control characters (C0, DEL, C1) and backslashes never belong in a path we return to.
// eslint-disable-next-line no-control-regex -- the point of the check is to match them
const FORBIDDEN = /[\u0000-\u001f\u007f-\u009f\\]/;

// "/%2F/x" and "/%5Cx" read as another site once something decodes them.
const ENCODED_SLASH_FIRST = /^\/(%2f|%5c)/i;

export interface ReturnState {
  returnTo: string;
}

// Accepts only a same-app relative path (path, search, hash) and returns it, or null.
export function safeReturnPath(value: unknown): string | null {
  if (typeof value !== "string" || value === "" || value.length > MAX_LENGTH) return null;
  if (!value.startsWith("/") || value.startsWith("//") || FORBIDDEN.test(value)) return null;
  let url: URL;
  try {
    url = new URL(value, BASE);
  } catch {
    return null;
  }
  if (url.origin !== BASE) return null;
  // Dot segments are gone now, but they can leave a doubled slash at the start ("/.//x"),
  // which a router reads as another site, or as an auth path with a different spelling.
  const { pathname } = url;
  if (pathname.startsWith("//") || ENCODED_SLASH_FIRST.test(pathname)) return null;
  const path = pathname.replace(/\/{2,}/g, "/").replace(/(.)\/$/, "$1");
  if (AUTH_PATHS.has(path)) return null;
  return `${pathname}${url.search}${url.hash}`;
}

// The return path that a navigation state carries, or null.
export function returnPathOf(state: unknown): string | null {
  if (typeof state !== "object" || state === null || !("returnTo" in state)) return null;
  return safeReturnPath(state.returnTo);
}
