import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "./membersApi";
import type { MemberApi } from "./membersApi";

export type ContactProfile = components["schemas"]["ContactProfile"];
export type ContactProfileRequest = components["schemas"]["ContactProfileRequest"];

export async function getContacts(client: ApiClient, api: MemberApi, rid: string) {
  const params = { params: { path: { rid } } };
  return outcome(
    api === "admin"
      ? await client.GET("/api/admin/restaurants/{rid}/profile", params)
      : await client.GET("/api/restaurants/{rid}/profile", params),
  );
}

export async function putContacts(
  client: ApiClient,
  api: MemberApi,
  rid: string,
  body: ContactProfileRequest,
) {
  const params = { params: { path: { rid } }, body };
  return outcome(
    api === "admin"
      ? await client.PUT("/api/admin/restaurants/{rid}/profile", params)
      : await client.PUT("/api/restaurants/{rid}/profile", params),
  );
}
