import {
  act,
  cleanup,
  configure,
  fireEvent,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { sessionOf } from "@menuly/dashboard-shell/testing";
import { LiveOrders } from "./LiveOrders";
import { useFeed } from "./useFeed";
import { base, call, line, order, phone, rid, table, tableId, view } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const LIVE = `GET ${base}/orders/live`;
type Mounted = { beeper: ReturnType<typeof newBeeper>; askMs: number; fullMs: number };
type Handler = Parameters<typeof scripted>[0][string];

const newBeeper = () => ({ unlock: vi.fn(), play: vi.fn() });

function mount(
  routes: Record<string, Handler>,
  { beeper = newBeeper(), askMs, fullMs }: Partial<Mounted> = {},
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({ kind: "restaurant" }),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <LiveOrders
        rid={rid}
        pollMs={20}
        {...(askMs ? { askMs } : {})}
        {...(fullMs ? { fullMs } : {})}
        beeper={beeper}
      />
    </AuthGate>,
    "/",
  );
  return { seen, beeper };
}

const posted = (seen: ReturnType<typeof mount>["seen"], path: string) =>
  seen.filter((s) => s.method !== "GET" && s.path === `${base}${path}`);

const click = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));

const waitingTable: Reply = { body: view({ tables: [table({ phones: [phone()] })] }) };

describe("live orders", () => {
  it("asks for one tap before sound", async () => {
    const { beeper } = mount({ [LIVE]: { body: view({ calls: [call()] }) } });
    await screen.findByText("Table 4 calls the waiter");
    expect(beeper.play).not.toHaveBeenCalled();
    click("Turn sound on");
    expect(beeper.unlock).toHaveBeenCalled();
    expect(beeper.play).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: "Turn sound on" })).toBeNull();
  });

  it("catches up after a lost connection", async () => {
    let n = 0;
    let lost = true;
    const { beeper, seen } = mount({
      [LIVE]: () => {
        n++;
        if (n === 1) return { body: view({ change_no: 5 }) };
        if (lost) return problem(502, "bad_gateway");
        return {
          body: view({
            change_no: 9,
            orders: [order(), order({ id: "o2", table_label: "Table 7" })],
          }),
        };
      },
    });
    await screen.findByText("No orders right now.");
    click("Turn sound on");
    await screen.findByText("Connection lost. Trying again.");
    lost = false;
    await screen.findByRole("heading", { name: /Table 7/ });
    expect(screen.queryByText("Connection lost. Trying again.")).toBeNull();
    await waitFor(() => expect(beeper.play).toHaveBeenCalledTimes(1));
    expect(seen.some((s) => s.search === "?since=5")).toBe(true);
  });

  it("says the connection is lost when a request gets no answer", async () => {
    let n = 0;
    mount(
      { [LIVE]: () => (++n === 1 ? { body: view() } : new Promise<never>(() => undefined)) },
      { askMs: 50 },
    );
    expect(await screen.findByText("Connection lost. Trying again.")).toBeDefined();
  });

  // What only a full read can tell: a rename, a new right to cancel, an order that aged out.
  it("reads everything again from time to time", async () => {
    let full = 0;
    mount(
      {
        [LIVE]: (s) =>
          s.search === "?since=0"
            ? { body: view({ orders: ++full === 1 ? [order()] : [] }) }
            : { body: view() },
      },
      { fullMs: 60 },
    );
    await screen.findByRole("heading", { name: /Table 4/ });
    expect(await screen.findByText("No orders right now.")).toBeDefined();
  });

  it("shows the tables in their numbers' order from the first read", async () => {
    const waiting = (table_id: string, label: string) =>
      table({ table_id, label, phones: [phone({ id: table_id })] });
    mount({
      [LIVE]: { body: view({ tables: [waiting("t10", "Table 10"), waiting("t2", "Table 2")] }) },
    });
    await screen.findByRole("heading", { name: /Table 10/ });
    const names = screen.getAllByRole("heading", { name: /Table/ }).map((h) => h.textContent);
    expect(names[0]).toContain("Table 2");
  });

  it("asks again after Log in again, when the login still holds", async () => {
    let n = 0;
    mount({
      [LIVE]: () => (++n === 2 ? problem(401, "unauthenticated") : { body: view() }),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Log in again" }));
    await act(() => vi.waitFor(() => expect(n).toBeGreaterThan(2)));
    expect(screen.queryByRole("button", { name: "Log in again" })).toBeNull();
  });

  it("says when it may not show the orders, and keeps asking", async () => {
    let n = 0;
    mount({
      [LIVE]: () => (++n === 1 ? problem(403, "forbidden_capability") : { body: view() }),
    });
    await screen.findByText("You cannot see the live orders now. Ask the owner or a manager.");
    expect(await screen.findByText("No orders right now.")).toBeDefined();
  });

  it("keeps the sound on when the page is opened again", async () => {
    const beeper = newBeeper();
    mount({ [LIVE]: { body: view() } }, { beeper });
    await screen.findByText("No orders right now.");
    click("Turn sound on");
    cleanup();

    mount({ [LIVE]: { body: view({ change_no: 2, orders: [order()] }) } }, { beeper });
    await screen.findByRole("heading", { name: /Table 4/ });
    expect(screen.queryByRole("button", { name: "Turn sound on" })).toBeNull();
    // What came while the page was closed sounds once it is back. The sound follows the
    // drawing of the order, so it is waited for.
    await waitFor(() => expect(beeper.play).toHaveBeenCalledTimes(1));
  });

  it("says that the login ended", async () => {
    let n = 0;
    mount({
      [LIVE]: () => (++n === 1 ? { body: view() } : problem(401, "unauthenticated")),
    });
    await screen.findByText("Your login has ended. Log in again to see new orders.");
    expect(screen.getByRole("button", { name: "Log in again" })).toBeDefined();
  });

  it("enters a PIN and shows the tries left", async () => {
    const { seen } = mount({
      [LIVE]: waitingTable,
      [`POST ${base}/tables/${tableId}/pin`]: problem(422, "pin_wrong", { tries_left: "4" }),
    });
    await screen.findByText("Phone waiting for PIN");
    click("Enter PIN");
    fireEvent.change(screen.getByLabelText("PIN on the phone"), { target: { value: "1234" } });
    click("Let in");
    await screen.findByText("This PIN is not for Table 4. 4 tries left.");
    expect(posted(seen, `/tables/${tableId}/pin`)[0]?.body).toEqual({ pin: "1234" });
  });

  it("counts minutes from the server's time, not the device's", async () => {
    mount({ [LIVE]: waitingTable });
    await screen.findByText("2 min");
  });

  it("cancel asks twice", async () => {
    const o = order();
    const path = `/orders/${o.id}/lines/${o.lines[0]?.id}/cancel`;
    const { seen } = mount({
      [LIVE]: { body: view({ orders: [o] }) },
      [`POST ${base}${path}`]: { status: 204 },
    });
    await screen.findByText(/Masala Dosa/);
    click("Cancel Masala Dosa");
    expect(posted(seen, path)).toHaveLength(0);
    fireEvent.click(screen.getByRole("radio", { name: "Sold out" }));
    click("Cancel this dish");
    await vi.waitFor(() =>
      expect(posted(seen, path)[0]?.body).toEqual({ reason_code: "sold_out" }),
    );
  });

  it("hides Cancel where the rule refuses it", async () => {
    mount({
      [LIVE]: { body: view({ orders: [order({ lines: [line({ can_cancel: false })] })] }) },
    });
    await screen.findByText(/Masala Dosa/);
    expect(screen.queryByRole("button", { name: /^Cancel/ })).toBeNull();
  });

  it("confirms an order, marks it served and says it is not paid", async () => {
    const o = order({ lines: [line({ state: "waiting_for_staff" })] });
    let confirmed = false;
    const { seen } = mount({
      [LIVE]: () => ({
        body: view({
          change_no: confirmed ? 2 : 1,
          orders: [confirmed ? order() : o],
        }),
      }),
      [`POST ${base}/orders/${o.id}/confirm`]: () => {
        confirmed = true;
        return { status: 204 };
      },
      [`PUT ${base}/orders/${o.id}/served`]: { status: 204 },
    });
    await screen.findByText("Not paid");
    click("Confirm");
    await screen.findByRole("button", { name: "Mark served" });
    click("Mark served");
    await vi.waitFor(() =>
      expect(posted(seen, `/orders/${o.id}/served`)[0]?.body).toEqual({ is_served: true }),
    );
  });

  it("keeps an order's actions, confirm before served", async () => {
    const o = order({
      lines: [
        line({ state: "waiting_for_staff" }),
        line({ id: "00000000-0000-0000-0000-0000000000c2", state: "in_kitchen" }),
      ],
    });
    mount({ [LIVE]: { body: view({ orders: [o] }) } });
    const card = (await screen.findByText("Not paid")).closest("li") as HTMLElement;
    const names = within(card)
      .getAllByRole("button")
      .map((b) => b.textContent);
    expect(names.slice(-2)).toEqual(["Confirm", "Mark served"]);
  });

  it("marks one of three as takeaway", async () => {
    const o = order({ lines: [line({ quantity: 3 })] });
    const path = `/orders/${o.id}/lines/${o.lines[0]?.id}/takeaway`;
    const { seen } = mount({
      [LIVE]: { body: view({ orders: [o] }) },
      [`PUT ${base}${path}`]: { status: 204 },
    });
    await screen.findByText(/Masala Dosa/);
    fireEvent.change(screen.getByLabelText("Takeaway: Masala Dosa"), { target: { value: "1" } });
    await vi.waitFor(() =>
      expect(posted(seen, path)[0]?.body).toEqual({ from_quantity: 3, quantity: 1 }),
    );
  });

  it("answers calls and shows the cooking requests", async () => {
    const o = order({
      lines: [
        line({
          requests: [{ code: "less_spicy", names: { en: "Less spicy" } }],
          note: "no coriander",
        }),
      ],
    });
    const c = call();
    const { seen } = mount({
      [LIVE]: { body: view({ orders: [o], calls: [c] }) },
      [`POST ${base}/waiter-calls/${c.id}/on-my-way`]: { status: 204 },
    });
    await screen.findByText("Less spicy");
    expect(screen.getByText("Note: no coriander")).toBeDefined();
    click("On my way");
    await vi.waitFor(() => expect(posted(seen, `/waiter-calls/${c.id}/on-my-way`)).toHaveLength(1));
  });

  it("chooses the main phone and closes a table after a second tap", async () => {
    const a = phone({ state: "connected", is_main: true, connected_at: "2026-01-01T10:00:00Z" });
    const b = phone({ id: "f2", state: "connected", connected_at: "2026-01-01T10:01:00Z" });
    const t = table({ visit: { id: "v1", opened_at: "2026-01-01T10:00:00Z" }, phones: [a, b] });
    const { seen } = mount({
      [LIVE]: { body: view({ tables: [t] }) },
      [`POST ${base}/table-phones/f2/make-main`]: { status: 204 },
      [`POST ${base}/tables/${tableId}/close`]: problem(409, "table_not_empty"),
    });
    const card = (await screen.findByRole("heading", { name: "Table 4" })).closest(
      "li",
    ) as HTMLElement;
    expect(within(card).getByText("Main phone")).toBeDefined();
    click("Make main");
    await vi.waitFor(() => expect(posted(seen, "/table-phones/f2/make-main")).toHaveLength(1));
    click("Close table");
    expect(posted(seen, `/tables/${tableId}/close`)).toHaveLength(0);
    await act(async () => click("Close Table 4"));
    await screen.findByText("Cancel the dishes before closing the table.");
  });

  it("folds served orders away", async () => {
    mount({ [LIVE]: { body: view({ orders: [order({ served_at: "2026-01-01T10:04:30Z" })] }) } });
    const summary = await screen.findByText("Served (1)");
    expect(summary.closest("details")?.open).toBe(false);
  });
});

describe("the kitchen on the live orders page", () => {
  it("says that the kitchen screen is silent, and stops saying it", async () => {
    let answered = false;
    mount({
      [LIVE]: () => ({
        body: answered
          ? view({ change_no: 2 })
          : view({ kitchen_silent_since: "2026-01-01T10:01:30Z" }),
      }),
    });
    await screen.findByText(
      "The kitchen screen has not answered for 3 min. Tell the kitchen about new orders.",
    );
    answered = true;
    await waitFor(() => expect(screen.queryByText(/kitchen screen has not answered/)).toBeNull());
  });

  it("marks a fully ready order", async () => {
    const ready = order({ lines: [line({ state: "ready" })] });
    const half = order({
      id: "o2",
      table_label: "Table 7",
      lines: [line({ state: "ready" }), line({ id: "c2", state: "being_made" })],
    });
    mount({ [LIVE]: { body: view({ orders: [ready, half] }) } });
    const card = (name: RegExp) =>
      screen.getByRole("heading", { name }).closest("li") as HTMLElement;
    await screen.findByRole("heading", { name: /Table 7/ });
    expect(within(card(/Table 4/)).getByText("Ready to serve")).toBeDefined();
    expect(within(card(/Table 7/)).queryByText("Ready to serve")).toBeNull();
  });
});

describe("useFeed", () => {
  // A new `ask` or `merge` on each render would restart the loop.
  it("a render does not ask again", async () => {
    const ask = vi.fn(() => Promise.resolve({ data: { change_no: 1 }, response: new Response() }));
    const merge = (_: { change_no: number } | null, next: { change_no: number }) => next;
    const { result, rerender } = renderHook(() => useFeed(ask, merge));
    await waitFor(() => expect(result.current.view).not.toBeNull());
    rerender();
    rerender();
    expect(ask).toHaveBeenCalledTimes(1);
  });
});

// A read-only restaurant only ends what is open (D-31): the server refuses the rest.
describe("a read-only restaurant's live orders", () => {
  it("offers confirming and closing, and nothing new", async () => {
    const connected = phone({ state: "connected" });
    const { client } = scripted({
      "GET /api/auth/session": sessionOf({ kind: "restaurant" }),
      [LIVE]: {
        body: view({
          orders: [order({ lines: [line({ state: "waiting_for_staff" })] })],
          tables: [
            table({
              phones: [connected, phone({ id: "other" })],
              visit: { opened_at: "2026-01-01T10:00:00Z" },
            } as never),
          ],
          calls: [call()],
        }),
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <ReadOnlyContext.Provider value={true}>
          <LiveOrders rid={rid} pollMs={20} beeper={newBeeper()} />
        </ReadOnlyContext.Provider>
      </AuthGate>,
      "/",
    );
    expect(await screen.findByRole("button", { name: "Confirm" })).toBeDefined();
    expect(screen.getByRole("button", { name: "Close table" })).toBeDefined();
    for (const name of [/remove/i, /make main/i, /clear/i, /PIN/i]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
    expect(screen.queryByRole("combobox")).toBeNull();
  });
});
