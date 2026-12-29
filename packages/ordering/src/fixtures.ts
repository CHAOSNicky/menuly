import type { components } from "@menuly/api-client";

// Test data of the live page. Values are placeholders.
type View = components["schemas"]["LiveView"];
type Table = components["schemas"]["LiveTable"];
type Phone = components["schemas"]["LivePhone"];
type Order = components["schemas"]["LiveOrder"];
type Line = components["schemas"]["LiveLine"];
type Call = components["schemas"]["LiveCall"];

export const rid = "00000000-0000-0000-0000-0000000000a1";
export const tableId = "00000000-0000-0000-0000-00000000007a";
export const base = `/api/restaurants/${rid}`;
const now = "2026-01-01T10:05:00Z";

export function view(over: Partial<View> = {}): View {
  return { change_no: 1, now, tables: [], orders: [], calls: [], ...over };
}

export function phone(over: Partial<Phone> = {}): Phone {
  return {
    id: "00000000-0000-0000-0000-0000000000f1",
    state: "waiting_for_pin",
    is_main: false,
    waiting_since: "2026-01-01T10:03:00Z",
    staff_called: false,
    staff_on_the_way: false,
    ...over,
  };
}

export function table(over: Partial<Table> = {}): Table {
  return { table_id: tableId, label: "Table 4", phones: [], ...over };
}

export function line(over: Partial<Line> = {}): Line {
  return {
    id: "00000000-0000-0000-0000-0000000000c1",
    names: { en: { name: "Masala Dosa" } },
    quantity: 1,
    unit_paise: 8000,
    takeaway: false,
    state: "in_kitchen",
    requests: [],
    can_cancel: true,
    ...over,
  };
}

export function order(over: Partial<Order> = {}): Order {
  return {
    id: "00000000-0000-0000-0000-0000000000b1",
    source: "table",
    table_id: tableId,
    table_label: "Table 4",
    placed_at: "2026-01-01T10:04:00Z",
    closed: false,
    lines: [line()],
    ...over,
  };
}

export function call(over: Partial<Call> = {}): Call {
  return {
    id: "00000000-0000-0000-0000-0000000000d1",
    table_id: tableId,
    table_label: "Table 4",
    called_at: "2026-01-01T10:04:00Z",
    answered: false,
    ...over,
  };
}

type Kitchen = components["schemas"]["KitchenView"];
type KitchenOrder = components["schemas"]["KitchenOrder"];
type KitchenLine = components["schemas"]["KitchenLine"];

export function kitchenView(over: Partial<Kitchen> = {}): Kitchen {
  return { change_no: 1, now, locale: "en", orders: [], ...over };
}

export function dish(over: Partial<KitchenLine> = {}): KitchenLine {
  return {
    id: "00000000-0000-0000-0000-0000000000c1",
    names: { en: { name: "Masala Dosa" } },
    quantity: 1,
    takeaway: false,
    pack_changed: false,
    state: "in_kitchen",
    requests: [],
    ...over,
  };
}

export function ticket(over: Partial<KitchenOrder> = {}): KitchenOrder {
  return {
    id: "00000000-0000-0000-0000-0000000000b1",
    closed: false,
    source: "table",
    table_label: "Table 4",
    kitchen_at: "2026-01-01T10:02:00Z",
    lines: [dish()],
    ...over,
  };
}
