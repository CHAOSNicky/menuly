import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { sessionOf } from "@menuly/dashboard-shell/testing";
import { base, rid, tableId } from "./fixtures";
import { TakeOrder } from "./TakeOrder";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const DOSA = "00000000-0000-0000-0000-0000000000d1";
const FISH = "00000000-0000-0000-0000-0000000000d2";
const IDLI = "00000000-0000-0000-0000-0000000000d3";
const PLATE = "00000000-0000-0000-0000-0000000000e1";

const dish = (id: string, name: string, extra: object = {}) => ({
  id,
  names: { en: name },
  is_available: true,
  is_on_request: false,
  prices: [{ id: PLATE, amount_paise: 8000 }],
  ...extra,
});

const orderMenu = {
  menu: {
    tax_display: "inclusive",
    categories: [
      {
        id: "c1",
        names: { en: "Tiffin" },
        dishes: [
          dish(DOSA, "Masala Dosa"),
          dish(FISH, "Fish Fry", { is_on_request: true, prices: [] }),
          dish(IDLI, "Idli", { is_available: false }),
        ],
      },
    ],
    cooking_requests: [{ code: "less_spicy", names: { en: "Less spicy" } }],
  },
  tables: [{ id: tableId, label: "Table 4" }],
  is_ordering_on: true,
};

const SEND = `POST ${base}/orders`;
type Handler = Parameters<typeof scripted>[0][string];

function mount(routes: Record<string, Handler>) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({ kind: "restaurant" }),
    [`GET ${base}/orders/menu`]: { body: orderMenu },
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <TakeOrder rid={rid} />
    </AuthGate>,
    "/",
  );
  return () => seen.filter((s) => s.method === "POST");
}

type Sent = { client_order_id: string; lines: object[]; [key: string]: unknown };

const click = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));
const change = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

async function addDosa() {
  fireEvent.click(await screen.findByRole("button", { name: /^Add Masala Dosa/ }));
}

describe("take an order", () => {
  it("a double tap sends one order, and a retry keeps its ID", async () => {
    let n = 0;
    const sent = mount({
      [SEND]: () =>
        ++n === 1 ? problem(500, "internal") : { status: 201, body: { order_id: "o" } },
    });
    await addDosa();
    change("Table", tableId);
    click("Send order");
    click("Send order");
    await screen.findByText("No answer. Send the same order again to be sure it arrived.");
    expect(sent()).toHaveLength(1);
    // Until an answer comes the order stays as it was sent, so no change is lost unseen.
    const add = screen.getByRole("button", { name: "Add Masala Dosa" });
    expect(add.closest("fieldset")?.disabled).toBe(true);
    click("Send order");
    await screen.findByText("Order sent.");
    const [first, second] = sent().map((s) => s.body as Sent);
    expect(second?.client_order_id).toBe(first?.client_order_id);
    expect(second).toEqual({
      client_order_id: first?.client_order_id,
      source: "table",
      table_id: tableId,
      lines: [{ item_id: DOSA, price_entry_id: PLATE, quantity: 1 }],
    });
    // The next order is a new one.
    await addDosa();
    change("Table", tableId);
    click("Send order");
    await waitFor(() => expect(sent()).toHaveLength(3));
    expect((sent()[2]?.body as Sent).client_order_id).not.toBe(first?.client_order_id);
  });

  it("asks for a price on request", async () => {
    const sent = mount({ [SEND]: { status: 201, body: { order_id: "o" } } });
    fireEvent.click(await screen.findByRole("button", { name: "Add Fish Fry" }));
    change("Price of Fish Fry in rupees", "0");
    click("Add to order");
    expect(screen.getByText("Type a price above zero.")).toBeDefined();
    change("Price of Fish Fry in rupees", "250");
    click("Add to order");
    change("Table", tableId);
    click("Send order");
    await screen.findByText("Order sent.");
    expect((sent()[0]?.body as Sent).lines).toEqual([
      { item_id: FISH, quantity: 1, typed_price_paise: 25000 },
    ]);
  });

  it("needs a name without a table", async () => {
    const sent = mount({ [SEND]: { status: 201, body: { order_id: "o" } } });
    await addDosa();
    fireEvent.click(screen.getByRole("radio", { name: "Phone order" }));
    click("Send order");
    const name = screen.getByLabelText<HTMLInputElement>("Customer's name");
    expect(name.validity.valueMissing).toBe(true);
    expect(sent()).toHaveLength(0);
    change("Customer's name", "Ravi");
    click("Send order");
    await screen.findByText("Order sent.");
    expect(sent()[0]?.body).toMatchObject({ source: "takeaway", customer_name: "Ravi" });
    expect(sent()[0]?.body).not.toHaveProperty("table_id");
  });

  it("marks one of three as takeaway", async () => {
    const sent = mount({ [SEND]: { status: 201, body: { order_id: "o" } } });
    await addDosa();
    await addDosa();
    await addDosa();
    change("Takeaway: Masala Dosa", "1");
    fireEvent.click(screen.getByRole("checkbox", { name: "Less spicy" }));
    change("Note for Masala Dosa", "no coriander");
    change("Table", tableId);
    click("Send order");
    await screen.findByText("Order sent.");
    const rest = { item_id: DOSA, price_entry_id: PLATE, request_codes: ["less_spicy"] };
    expect((sent()[0]?.body as Sent).lines).toEqual([
      { ...rest, note: "no coriander", quantity: 2 },
      { ...rest, note: "no coriander", quantity: 1, takeaway: true },
    ]);
  });

  it("cannot add a sold-out dish", async () => {
    mount({});
    const add = await screen.findByRole<HTMLButtonElement>("button", { name: /^Add Idli/ });
    expect(add.disabled).toBe(true);
    expect(within(add.closest("li") as HTMLElement).getByText("Sold out")).toBeDefined();
  });

  it("names the dish that sold out and takes it off the order", async () => {
    mount({ [SEND]: problem(422, "item_unavailable", { [DOSA]: "item_unavailable" }) });
    await addDosa();
    change("Table", tableId);
    click("Send order");
    expect(await screen.findByText("Sold out now, taken off the order: Masala Dosa")).toBeDefined();
    expect(screen.getByText("No dishes added yet.")).toBeDefined();
  });

  it("says the total when the server charged another price", async () => {
    mount({ [SEND]: { status: 201, body: { order_id: "o1", total_paise: 12000 } } });
    await addDosa();
    change("Table", tableId);
    click("Send order");
    expect(await screen.findByText("Order sent. The total is now ₹120.")).toBeDefined();
  });

  it("lists the tables by their numbers", async () => {
    mount({
      [`GET ${base}/orders/menu`]: {
        body: {
          ...orderMenu,
          tables: [
            { id: "t10", label: "Table 10" },
            { id: "t2", label: "Table 2" },
          ],
        },
      },
    });
    const select = await screen.findByLabelText("Table");
    expect(
      within(select)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Choose a table", "Table 2", "Table 10"]);
  });
});
