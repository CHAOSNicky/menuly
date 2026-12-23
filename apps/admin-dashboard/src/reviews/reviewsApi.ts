import { outcome } from "@menuly/dashboard-shell";
import type { ApiClient } from "@menuly/api-client";

export type AssigneeFilter = "me" | "unassigned" | "any";
export type StateFilter = "open" | "closed";

// The calls of the review queue and of one request.
export async function getQueue(client: ApiClient, assignee: AssigneeFilter, state: StateFilter) {
  return outcome(
    await client.GET("/api/admin/review-requests", { params: { query: { assignee, state } } }),
  );
}

export async function getReviewAssignees(client: ApiClient) {
  return outcome(await client.GET("/api/admin/review-assignees"));
}

export async function cancelReview(client: ApiClient, rid: string, id: string, version: number) {
  return outcome(
    await client.POST("/api/admin/restaurants/{rid}/review-requests/{id}/cancel", {
      params: { path: { rid, id } },
      body: { version },
    }),
  );
}
