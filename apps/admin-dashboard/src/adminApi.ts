import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient, components } from "@menuly/api-client";

export type RestaurantKind = components["schemas"]["RestaurantKind"];
export type RestaurantSummary = components["schemas"]["RestaurantSummary"];
export type RestaurantDetail = components["schemas"]["RestaurantDetail"];
export type InternalUser = components["schemas"]["InternalUser"];
export type Assignee = { id: string; full_name: string };

export const KINDS: RestaurantKind[] = ["pilot", "test", "demo", "internal"];
export const TEAM_ROLES = ["platform_owner", "menuly_admin", "photographer", "support"] as const;
export type TeamRole = (typeof TEAM_ROLES)[number];
export type VerificationMethod = components["schemas"]["TotpResetRequest"]["verification_method"];
export const VERIFICATION_METHODS: VerificationMethod[] = [
  "video_call",
  "in_person",
  "phone_known_number",
];

export async function listRestaurants(
  client: ApiClient,
  query: { assignee?: string; kind?: RestaurantKind; q?: string; cursor?: string },
) {
  return outcome(await client.GET("/api/admin/restaurants", { params: { query } }));
}

export async function listAssignees(client: ApiClient) {
  return outcome(await client.GET("/api/admin/assignees"));
}

export async function createRestaurant(
  client: ApiClient,
  body: components["schemas"]["RestaurantCreateRequest"],
) {
  return outcome(await client.POST("/api/admin/restaurants", { body }));
}

export async function getRestaurant(client: ApiClient, rid: string) {
  return outcome(await client.GET("/api/admin/restaurants/{rid}", { params: { path: { rid } } }));
}

export async function patchRestaurant(
  client: ApiClient,
  rid: string,
  body: components["schemas"]["RestaurantDetailsRequest"],
) {
  return outcome(
    await client.PATCH("/api/admin/restaurants/{rid}", { params: { path: { rid } }, body }),
  );
}

export async function changeSlug(client: ApiClient, rid: string, slug: string, version: number) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/slug", {
      params: { path: { rid } },
      body: { slug, version },
    }),
  );
}

export async function inviteOwner(
  client: ApiClient,
  rid: string,
  body: { email: string; full_name: string; ui_locale: components["schemas"]["UILocale"] },
) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/owner-invitation", {
      params: { path: { rid } },
      body,
    }),
  );
}

export async function listTeam(client: ApiClient) {
  return outcome(await client.GET("/api/admin/internal-users"));
}

export async function inviteTeamMember(
  client: ApiClient,
  body: components["schemas"]["InternalUserInviteRequest"],
) {
  return outcome(await client.POST("/api/admin/internal-users", { body }));
}

export async function setRoles(client: ApiClient, id: string, roles: string[]) {
  return outcome(
    await client.PUT("/api/admin/internal-users/{id}/roles", {
      params: { path: { id } },
      body: { roles },
    }),
  );
}

export async function disableUser(client: ApiClient, id: string) {
  return outcome(
    await client.POST("/api/admin/internal-users/{id}/disable", { params: { path: { id } } }),
  );
}

export async function resetTotp(client: ApiClient, id: string, method: VerificationMethod) {
  return outcome(
    await client.POST("/api/admin/users/{id}/totp-reset", {
      params: { path: { id } },
      body: { verification_method: method },
    }),
  );
}

export async function getVocabulary(client: ApiClient) {
  return outcome(await client.GET("/api/admin/vocabulary"));
}

export async function approveVocabulary(
  client: ApiClient,
  locale: "kn" | "hi" | "ta",
  labels: { kind: string; code: string; seen: string; label: string }[],
) {
  return outcome(
    await client.POST("/api/admin/vocabulary/{locale}/approve", {
      params: { path: { locale } },
      body: { labels },
    }),
  );
}
