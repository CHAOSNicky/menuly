import type { components } from "@menuly/api-client";

export type Table = components["schemas"]["PublicTable"];
export type Phone = components["schemas"]["PublicPhone"];
export type OrderLine = components["schemas"]["PublicOrderLine"];

// This phone's own key for one table: 32 random bytes, made once and kept (D-124). The
// server keeps only its hash.
export function phoneKey(code: string): string {
  const name = `menuly.table.${code}`;
  const held = localStorage.getItem(name);
  if (held) return held;
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  const key = btoa(String.fromCharCode(...bytes))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replace(/=+$/, "");
  localStorage.setItem(name, key);
  return key;
}

export interface Answer {
  status: number;
  code: string;
  data: unknown;
}

// One call to the guest's API of this restaurant's host. Status 0 is no answer.
export async function ask(path: string, key: string, body?: unknown): Promise<Answer> {
  try {
    const response = await fetch(`/api/public${path}`, {
      method: body === undefined ? "GET" : "POST",
      // A request that hangs is given up, so the page asks again.
      signal: AbortSignal.timeout(10_000),
      headers: {
        Authorization: `Bearer ${key}`,
        ...(body === undefined ? {} : { "Content-Type": "application/json" }),
      },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    });
    const data: unknown = response.status === 204 ? null : await response.json();
    const code = (data as { code?: string } | null)?.code ?? "";
    return { status: response.status, code, data };
  } catch {
    return { status: 0, code: "", data: null };
  }
}
