import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { strings } from "./strings";
import TestTable from "./TestTable";

const table = {
  restaurant_name: "E2E Cafe",
  table_label: "Table 4",
  is_ordering_on: true,
  menu: {
    tax_display: "inclusive",
    categories: [
      {
        id: "c1",
        names: { en: "Tiffin" },
        dishes: [
          {
            id: "d1",
            names: { en: "Masala Dosa" },
            is_available: true,
            is_on_request: false,
            prices: [{ id: "e1", amount_paise: 8000 }],
          },
        ],
      },
    ],
    cooking_requests: [],
  },
};

const phone = (over: object = {}) => ({
  phone_id: "p1",
  table_label: "Table 4",
  state: "waiting_for_pin",
  pin: "4821",
  call_staff_from: "2026-01-01T10:00:00Z",
  staff_called: false,
  staff_on_the_way: false,
  is_main: false,
  other_phones: [],
  orders: [
    {
      id: "o1",
      placed_at: "2026-01-01T10:00:00Z",
      lines: [
        {
          names: { en: { name: "Masala Dosa" } },
          quantity: 1,
          unit_paise: 8000,
          state: "waiting_for_table",
          takeaway: false,
        },
      ],
    },
  ],
  now: "2026-01-01T10:05:00Z",
  ...over,
});

interface Sent {
  method: string;
  path: string;
  key: string | null;
  body: unknown;
}

// What the server says about this phone; null until it has sent an order.
let mine: object | null;
let sent: Sent[];
let refuse: string | null;
// Answers that come first, one each, before the usual ones.
let next: Record<string, [number, unknown][]>;

beforeEach(() => {
  localStorage.clear();
  mine = null;
  sent = [];
  refuse = null;
  next = {};
  vi.stubGlobal("fetch", (path: string, init: RequestInit = {}) => {
    const headers = new Headers(init.headers);
    const method = init.method ?? "GET";
    const body = typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
    sent.push({ method, path, key: headers.get("Authorization"), body });
    const answer = (status: number, data?: unknown) =>
      Promise.resolve(new Response(status === 204 ? null : JSON.stringify(data ?? {}), { status }));
    const first = next[path]?.shift();
    if (first) return answer(...first);
    if (path === "/api/public/tables/abc") return answer(200, table);
    if (path === "/api/public/table-phones/me") {
      return mine ? answer(200, mine) : answer(404, { code: "not_found" });
    }
    if (refuse) return answer(409, { code: refuse });
    if (path === "/api/public/orders") {
      mine = phone();
      return answer(200, mine);
    }
    return answer(204);
  });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const open = () => render(<TestTable code="abc" pollMs={20} />);
const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const posted = (path: string) => sent.filter((s) => s.method === "POST" && s.path === path);

async function orderDosa() {
  fireEvent.click(await screen.findByRole("button", { name: "Add Masala Dosa" }));
  click("Send order");
}

describe("the test page at a table", () => {
  it("says it is a test page and keeps search engines out", async () => {
    open();
    expect(await screen.findByRole("heading", { name: "E2E Cafe" })).toBeDefined();
    expect(screen.getByText("Test page")).toBeDefined();
    expect(document.querySelector('meta[name="robots"]')?.getAttribute("content")).toBe("noindex");
  });

  it("keeps its key and order after a reload", async () => {
    open();
    await orderDosa();
    await screen.findByText("4821");
    const key = posted("/api/public/orders")[0]?.key;
    expect(key).toMatch(/^Bearer [A-Za-z0-9_-]{43}$/);
    expect(posted("/api/public/orders")[0]?.body).toMatchObject({
      table_code: "abc",
      lines: [{ item_id: "d1", price_entry_id: "e1", quantity: 1 }],
    });
    cleanup();
    sent = [];
    open();
    await screen.findByText("4821");
    expect(screen.getByText("1 × Masala Dosa")).toBeDefined();
    expect(sent.find((s) => s.path === "/api/public/table-phones/me")?.key).toBe(key);
  });

  it("shows the PIN, Call the staff and the end", async () => {
    open();
    await orderDosa();
    await screen.findByText("4821");
    click("Call the staff");
    await waitFor(() => expect(posted("/api/public/table-phones/me/call-staff")).toHaveLength(1));
    mine = phone({ staff_called: true });
    await screen.findByText("The staff were called.");
    mine = phone({ staff_called: true, staff_on_the_way: true });
    await screen.findByText("Someone is on the way.");
    mine = phone({ state: "expired", pin: undefined, orders: [] });
    await screen.findByText("Please ask the staff.");
    expect(screen.queryByText("4821")).toBeNull();
  });

  it("asks Allow this phone with Yes and No", async () => {
    open();
    await orderDosa();
    const ask = (id: string) =>
      phone({
        state: "connected",
        pin: undefined,
        is_main: true,
        question: { phone_id: id, asked_at: "2026-01-01T10:05:00Z" },
      });
    mine = ask("p2");
    await screen.findByText("Allow this phone to order here?");
    mine = phone({ state: "connected", pin: undefined, is_main: true });
    click("Yes");
    await waitFor(() =>
      expect(posted("/api/public/table-phones/p2/answer")[0]?.body).toEqual({ allow: true }),
    );
    await waitFor(() => expect(screen.queryByText("Allow this phone to order here?")).toBeNull());
    mine = ask("p3");
    await screen.findByText("Allow this phone to order here?");
    click("No");
    await waitFor(() =>
      expect(posted("/api/public/table-phones/p3/answer")[0]?.body).toEqual({ allow: false }),
    );
  });

  it("calls the waiter from a connected phone", async () => {
    mine = phone({ state: "connected", pin: undefined });
    localStorage.setItem("menuly.table.abc", "A".repeat(43));
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Call the waiter" }));
    await waitFor(() => expect(posted("/api/public/waiter-calls")).toHaveLength(1));
  });

  it("says Please ask the staff when turned away", async () => {
    mine = phone({ state: "turned_away", pin: undefined, orders: [] });
    localStorage.setItem("menuly.table.abc", "A".repeat(43));
    open();
    expect(await screen.findByText("Please ask the staff to take your order.")).toBeDefined();
  });

  it("shows Disconnected after closing", async () => {
    mine = phone({ state: "connected", pin: undefined });
    localStorage.setItem("menuly.table.abc", "A".repeat(43));
    open();
    await screen.findByText("Connected.");
    mine = phone({ state: "ended", pin: undefined, orders: [] });
    expect(await screen.findByText("Disconnected")).toBeDefined();
  });

  it("says why an order was refused", async () => {
    refuse = "ordering_off";
    open();
    await orderDosa();
    expect(
      await screen.findByText("Ordering is switched off. Please ask the staff."),
    ).toBeDefined();
  });

  it("shows Call the staff only after five minutes", async () => {
    mine = phone({ call_staff_from: "2026-01-01T10:10:00Z" });
    localStorage.setItem("menuly.table.abc", "A".repeat(43));
    open();
    await screen.findByText("4821");
    expect(screen.queryByRole("button", { name: "Call the staff" })).toBeNull();
    mine = phone({ call_staff_from: "2026-01-01T10:10:00Z", now: "2026-01-01T10:10:01Z" });
    expect(await screen.findByRole("button", { name: "Call the staff" })).toBeDefined();
  });

  it("names a dish that sold out and takes it off the choice", async () => {
    next["/api/public/orders"] = [
      [422, { code: "item_unavailable", errors: { d1: "item_unavailable" } }],
    ];
    open();
    await orderDosa();
    expect(
      await screen.findByText("Sold out now, taken off your choice: Masala Dosa"),
    ).toBeDefined();
    expect(screen.queryByRole("button", { name: "Send order" })).toBeNull();
    // The menu is read again, so the dish shows as it is now.
    await waitFor(() =>
      expect(sent.filter((s) => s.path === "/api/public/tables/abc")).toHaveLength(2),
    );
  });

  it("shows what each ordered dish costs", async () => {
    mine = phone();
    localStorage.setItem("menuly.table.abc", "A".repeat(43));
    open();
    const orders = (await screen.findByText("Your orders")).closest("section") as HTMLElement;
    expect(within(orders).getByText("₹80")).toBeDefined();
  });

  it("keeps the order's ID when the server says to wait", async () => {
    next["/api/public/orders"] = [[429, { code: "throttled" }]];
    open();
    await orderDosa();
    await screen.findByText("Please wait a moment and try again.");
    click("Send order");
    await waitFor(() => expect(posted("/api/public/orders")).toHaveLength(2));
    const ids = posted("/api/public/orders").map(
      (s) => (s.body as { client_order_id: string }).client_order_id,
    );
    expect(ids[1]).toBe(ids[0]);
  });

  it("asks again for a table it could not read", async () => {
    next["/api/public/tables/abc"] = [[502, {}]];
    open();
    expect(await screen.findByRole("heading", { name: "E2E Cafe" })).toBeDefined();
  });

  it("drops the PIN of a phone the server no longer knows", async () => {
    mine = phone();
    localStorage.setItem("menuly.table.abc", "A".repeat(43));
    open();
    await screen.findByText("4821");
    mine = null;
    await waitFor(() => expect(screen.queryByText("4821")).toBeNull());
  });

  it("has every text in four languages", () => {
    const marks = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();
    const keys = Object.keys(strings.en) as (keyof typeof strings.en)[];
    const script = { kn: /[ಀ-೿]/, hi: /[ऀ-ॿ]/, ta: /[஀-௿]/ };
    for (const language of ["kn", "hi", "ta"] as const) {
      expect(Object.keys(strings[language]).sort()).toEqual([...keys].sort());
      for (const key of keys) {
        expect(strings[language][key]).toMatch(script[language]);
        expect(marks(strings[language][key])).toEqual(marks(strings.en[key]));
      }
    }
  });
});
