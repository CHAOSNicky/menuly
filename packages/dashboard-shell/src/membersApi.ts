import type { ApiClient, components } from "@menuly/api-client";

export type Member = components["schemas"]["Member"];
export type AssignableRole = components["schemas"]["AssignableRole"];
export type MemberApi = "restaurant" | "admin";

// What a call answered, the same for both sets of endpoints (the team's under
// /api/admin, the restaurant's own under /api/restaurants).
export interface Outcome<T = undefined> {
  ok: boolean;
  status: number;
  code: string | undefined;
  // Field name to error code of a 422 `validation` answer.
  errors: Record<string, string> | undefined;
  data: T | undefined;
}

export function outcome<T>(r: { response: Response; data?: T; error?: unknown }): Outcome<T> {
  const error = r.error as { code?: string; errors?: Record<string, string> } | undefined;
  return {
    ok: r.response.ok,
    status: r.response.status,
    code: error?.code,
    errors: error?.errors,
    data: r.data,
  };
}

export async function listMembers(client: ApiClient, api: MemberApi, rid: string) {
  const params = { params: { path: { rid } } };
  return outcome(
    api === "admin"
      ? await client.GET("/api/admin/restaurants/{rid}/members", params)
      : await client.GET("/api/restaurants/{rid}/members", params),
  );
}

export async function inviteMember(
  client: ApiClient,
  api: MemberApi,
  rid: string,
  body: components["schemas"]["MemberInviteRequest"],
) {
  const params = { params: { path: { rid } }, body };
  return outcome(
    api === "admin"
      ? await client.POST("/api/admin/restaurants/{rid}/members", params)
      : await client.POST("/api/restaurants/{rid}/members", params),
  );
}

export async function changeRole(
  client: ApiClient,
  api: MemberApi,
  rid: string,
  mid: string,
  body: components["schemas"]["MemberRoleRequest"],
) {
  const params = { params: { path: { rid, mid } }, body };
  return outcome(
    api === "admin"
      ? await client.PATCH("/api/admin/restaurants/{rid}/members/{mid}", params)
      : await client.PATCH("/api/restaurants/{rid}/members/{mid}", params),
  );
}

export async function removeMember(client: ApiClient, api: MemberApi, rid: string, mid: string) {
  const params = { params: { path: { rid, mid } } };
  return outcome(
    api === "admin"
      ? await client.DELETE("/api/admin/restaurants/{rid}/members/{mid}", params)
      : await client.DELETE("/api/restaurants/{rid}/members/{mid}", params),
  );
}

export async function transferOwnership(
  client: ApiClient,
  rid: string,
  body: components["schemas"]["OwnershipTransferRequest"],
) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/ownership-transfer", {
      params: { path: { rid } },
      body,
    }),
  );
}
