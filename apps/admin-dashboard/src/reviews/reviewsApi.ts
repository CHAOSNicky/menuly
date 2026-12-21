import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient, components } from "@menuly/api-client";

export type ReviewCreate = components["schemas"]["ReviewCreateRequest"];
export type ReviewUpdate = components["schemas"]["ReviewUpdateRequest"];
export type AssigneeFilter = "me" | "unassigned" | "any";
export type StateFilter = "open" | "closed";

// The calls of the review queue and the request builder (T8).
export async function getQueue(client: ApiClient, assignee: AssigneeFilter, state: StateFilter) {
  return outcome(
    await client.GET("/api/admin/review-requests", { params: { query: { assignee, state } } }),
  );
}

export async function getReviewAssignees(client: ApiClient) {
  return outcome(await client.GET("/api/admin/review-assignees"));
}

export async function getAdminMenu(client: ApiClient, rid: string) {
  return outcome(
    await client.GET("/api/admin/restaurants/{rid}/menu", { params: { path: { rid } } }),
  );
}

export async function createReview(client: ApiClient, rid: string, body: ReviewCreate) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/review-requests", {
      params: { path: { rid } },
      body,
    }),
  );
}

export async function updateReview(client: ApiClient, rid: string, id: string, body: ReviewUpdate) {
  return outcome(
    await client.PATCH("/api/admin/restaurants/{rid}/review-requests/{id}", {
      params: { path: { rid, id } },
      body,
    }),
  );
}

export async function sendReview(client: ApiClient, rid: string, id: string, version: number) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/review-requests/{id}/send", {
      params: { path: { rid, id } },
      body: { version },
    }),
  );
}

export async function cancelReview(client: ApiClient, rid: string, id: string, version: number) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/review-requests/{id}/cancel", {
      params: { path: { rid, id } },
      body: { version },
    }),
  );
}
