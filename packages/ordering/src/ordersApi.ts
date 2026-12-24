import type { ApiClient, components } from "@menuly/api-client";
import { outcome } from "@menuly/dashboard-shell";

export type LiveView = components["schemas"]["LiveView"];
export type LiveTable = components["schemas"]["LiveTable"];
export type LiveOrder = components["schemas"]["LiveOrder"];
export type LiveLine = components["schemas"]["LiveLine"];
export type CancelReason = "sold_out" | "ordered_by_mistake" | "changed_mind" | "other";

// The calls of the live orders page for one restaurant.
export function ordersApi(client: ApiClient, rid: string) {
  const table = (tid: string) => ({ params: { path: { rid, tid } } });
  const phone = (pid: string) => ({ params: { path: { rid, pid } } });
  const order = (oid: string) => ({ params: { path: { rid, oid } } });
  const dish = (oid: string, lid: string) => ({ params: { path: { rid, oid, lid } } });
  return {
    enterPin: async (tid: string, pin: string) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/tables/{tid}/pin", {
          ...table(tid),
          body: { pin },
        }),
      ),
    clearWaiting: async (tid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/tables/{tid}/clear-waiting", table(tid))),
    onMyWayToPhone: async (tid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/tables/{tid}/on-my-way", table(tid))),
    closeTable: async (tid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/tables/{tid}/close", table(tid))),
    removeAllPhones: async (tid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/tables/{tid}/remove-phones", table(tid))),
    makeMain: async (pid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/table-phones/{pid}/make-main", phone(pid))),
    removePhone: async (pid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/table-phones/{pid}/remove", phone(pid))),
    confirm: async (oid: string) =>
      outcome(await client.POST("/api/restaurants/{rid}/orders/{oid}/confirm", order(oid))),
    setServed: async (oid: string, served: boolean) =>
      outcome(
        await client.PUT("/api/restaurants/{rid}/orders/{oid}/served", {
          ...order(oid),
          body: { is_served: served },
        }),
      ),
    setTakeaway: async (oid: string, lid: string, from: number, quantity: number) =>
      outcome(
        await client.PUT("/api/restaurants/{rid}/orders/{oid}/lines/{lid}/takeaway", {
          ...dish(oid, lid),
          body: { from_quantity: from, quantity },
        }),
      ),
    cancelDish: async (oid: string, lid: string, code: CancelReason, reason: string) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/orders/{oid}/lines/{lid}/cancel", {
          ...dish(oid, lid),
          body: { reason_code: code, ...(code === "other" ? { reason } : {}) },
        }),
      ),
    answerCall: async (cid: string) =>
      outcome(
        await client.POST("/api/restaurants/{rid}/waiter-calls/{cid}/on-my-way", {
          params: { path: { rid, cid } },
        }),
      ),
  };
}

export type OrdersApi = ReturnType<typeof ordersApi>;
