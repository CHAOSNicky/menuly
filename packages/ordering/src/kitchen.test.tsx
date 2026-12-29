import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { sessionOf } from "@menuly/dashboard-shell/testing";
import { Kitchen } from "./Kitchen";
import { base, dish, kitchenView, rid, ticket } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const LIVE = `GET ${base}/kitchen/live`;
const MARK = `POST ${base}/kitchen/orders/o1/mark`;
const SEEN = `POST ${base}/kitchen/orders/o1/seen`;
type Handler = Parameters<typeof scripted>[0][string];
const newBeeper = () => ({ unlock: vi.fn(), play: vi.fn() });

function mount(routes: Record<string, Handler>, askMs = 10_000) {
  const beeper = newBeeper();
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({ kind: "restaurant" }),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <Kitchen
        rid={rid}
        pollMs={20}
        askMs={askMs}
        beeper={beeper}
        back={<a href="/back">Back</a>}
      />
    </AuthGate>,
    "/",
  );
  return { seen, beeper };
}

const shows = (orders: ReturnType<typeof ticket>[]): Reply => ({ body: kitchenView({ orders }) });
const one = (...lines: ReturnType<typeof dish>[]) => shows([ticket({ id: "o1", lines })]);
const bodyOf = (seen: ReturnType<typeof mount>["seen"], path: string) =>
  seen.filter((s) => s.method === "POST" && s.path === `${base}${path}`).map((s) => s.body);
const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const button = (name: string) => screen.queryByRole("button", { name });

const second = "00000000-0000-0000-0000-0000000000c2";
const third = "00000000-0000-0000-0000-0000000000c3";
const idli = (over = {}) => dish({ id: second, names: { en: { name: "Idli" } }, ...over });

describe("the kitchen screen", () => {
  it("shows orders oldest first with minutes in the kitchen", async () => {
    mount({
      [LIVE]: shows([
        ticket({ id: "o2", table_label: "Table 7", kitchen_at: "2026-01-01T10:04:00Z" }),
        ticket({ id: "o1", table_label: "Table 4", kitchen_at: "2026-01-01T10:02:00Z" }),
        ticket({
          id: "o3",
          source: "counter",
          table_label: "",
          customer_name: "Asha",
          kitchen_at: "2026-01-01T10:05:00Z",
        }),
      ]),
    });
    await screen.findByRole("heading", { name: "Table 4" });
    const names = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    expect(names).toEqual(["Table 4", "Table 7", "Counter · Asha"]);
    expect(screen.getByText("3 min")).toBeDefined();
  });

  it("marks a dish to pack in words, not only in colour", async () => {
    mount({ [LIVE]: one(dish({ takeaway: true }), idli({ pack_changed: true })) });
    await screen.findByText("PACK");
    expect(screen.getByText("changed")).toBeDefined();
  });

  it("sends what the cook saw", async () => {
    const { seen } = mount({
      [LIVE]: one(dish({ quantity: 2, takeaway: true })),
      [MARK]: { status: 204 },
    });
    await screen.findByRole("heading", { name: "Table 4" });
    click("Start: Masala Dosa, PACK");
    await waitFor(() =>
      expect(bodyOf(seen, "/kitchen/orders/o1/mark")).toEqual([
        {
          from: "in_kitchen",
          to: "being_made",
          dishes: [{ id: dish().id, quantity: 2, takeaway: true }],
        },
      ]),
    );
  });

  it("Start all takes only new dishes", async () => {
    const { seen } = mount({
      [LIVE]: one(dish(), idli({ state: "being_made" })),
      [MARK]: { status: 204 },
    });
    await screen.findByRole("heading", { name: "Table 4" });
    expect(button("All ready: Table 4")).toBeNull();
    click("Start all: Table 4");
    await waitFor(() =>
      expect(bodyOf(seen, "/kitchen/orders/o1/mark")).toEqual([
        {
          from: "in_kitchen",
          to: "being_made",
          dishes: [{ id: dish().id, quantity: 1, takeaway: false }],
        },
      ]),
    );
  });

  it("All ready shows only when nothing is new", async () => {
    const { seen } = mount({
      [LIVE]: one(dish({ state: "ready" }), idli({ state: "being_made" })),
      [MARK]: { status: 204 },
    });
    await screen.findByRole("heading", { name: "Table 4" });
    expect(button("Start all: Table 4")).toBeNull();
    click("All ready: Table 4");
    await waitFor(() =>
      expect(bodyOf(seen, "/kitchen/orders/o1/mark")).toEqual([
        {
          from: "being_made",
          to: "ready",
          dishes: [{ id: second, quantity: 1, takeaway: false }],
        },
      ]),
    );
  });

  it("undoes Start and Ready", async () => {
    const { seen } = mount({
      [LIVE]: one(dish({ state: "being_made" }), idli({ state: "ready" })),
      [MARK]: { status: 204 },
    });
    await screen.findByRole("heading", { name: "Table 4" });
    click("Undo: Masala Dosa");
    await waitFor(() => expect(bodyOf(seen, "/kitchen/orders/o1/mark")).toHaveLength(1));
    await waitFor(() => expect((button("Undo: Idli") as HTMLButtonElement).disabled).toBe(false));
    click("Undo: Idli");
    await waitFor(() =>
      expect(bodyOf(seen, "/kitchen/orders/o1/mark")).toMatchObject([
        { from: "being_made", to: "in_kitchen" },
        { from: "ready", to: "being_made" },
      ]),
    );
  });

  // The second of two quick taps lands on the button that took the first one's place.
  it("ignores a tap on a button that just changed", async () => {
    let state: "in_kitchen" | "being_made" = "in_kitchen";
    let change = 1;
    const { seen } = mount({
      [LIVE]: () => ({
        body: kitchenView({
          change_no: change,
          orders: [ticket({ id: "o1", lines: [dish({ state })] })],
        }),
      }),
      [MARK]: { status: 204 },
    });
    await screen.findByRole("button", { name: "Start all: Table 4" });
    state = "being_made";
    change++;
    await screen.findByRole("button", { name: "All ready: Table 4" });
    for (const name of ["All ready: Table 4", "Undo: Masala Dosa"]) {
      expect((button(name) as HTMLButtonElement).disabled).toBe(true);
      click(name);
    }
    await waitFor(() =>
      expect((button("All ready: Table 4") as HTMLButtonElement).disabled).toBe(false),
    );
    click("All ready: Table 4");
    await waitFor(() => expect(bodyOf(seen, "/kitchen/orders/o1/mark")).toHaveLength(1));
  });

  it("frees the buttons when a tap gets no answer", async () => {
    mount({ [LIVE]: one(dish()), [MARK]: () => new Promise<Reply>(() => {}) }, 100);
    await screen.findByRole("heading", { name: "Table 4" });
    click("Start: Masala Dosa");
    await screen.findByRole("alert");
    expect((button("Start: Masala Dosa") as HTMLButtonElement).disabled).toBe(false);
  });

  it("keeps a cancelled dish until Seen", async () => {
    const { seen } = mount({
      [LIVE]: one(dish({ state: "cancelled" })),
      [SEEN]: { status: 204 },
    });
    await screen.findByText("Cancelled");
    expect(button("Start: Masala Dosa")).toBeNull();
    click("Seen: Masala Dosa");
    await waitFor(() =>
      expect(bodyOf(seen, "/kitchen/orders/o1/seen")).toEqual([{ dishes: [dish().id] }]),
    );
  });

  it("folds fully ready orders away", async () => {
    mount({
      [LIVE]: shows([
        ticket({ id: "o1", table_label: "Table 4", lines: [dish({ state: "ready" })] }),
        ticket({
          id: "o2",
          table_label: "Table 7",
          lines: [dish({ state: "ready" }), dish({ id: third, state: "cancelled" })],
        }),
      ]),
    });
    const folded = (await screen.findByText("Ready (1)")).closest("details") as HTMLElement;
    expect(within(folded).getByRole("heading", { name: "Table 4" })).toBeDefined();
    // A cancelled dish still to be seen keeps its order in sight.
    expect(within(folded).queryByRole("heading", { name: "Table 7" })).toBeNull();
    expect(screen.getByRole("heading", { name: "Table 7" })).toBeDefined();
  });

  it.each([
    "version_conflict",
    "already_cancelled",
    "not_in_kitchen",
    "order_served",
    "table_closed",
  ])("says that the order changed (%s)", async (code) => {
    let refused = false;
    mount({
      [LIVE]: () =>
        refused
          ? { body: kitchenView({ change_no: 2, orders: [ticket({ id: "o1", lines: [idli()] })] }) }
          : one(dish()),
      [MARK]: () => {
        refused = true;
        return problem(409, code);
      },
    });
    await screen.findByRole("heading", { name: "Table 4" });
    click("Start: Masala Dosa");
    await screen.findByText("This order just changed. Look again.");
    await screen.findByText("1 × Idli");
  });

  it("catches up after a lost connection", async () => {
    let n = 0;
    let lost = true;
    const { beeper, seen } = mount({
      [LIVE]: () => {
        if (++n === 1) return { body: kitchenView({ change_no: 5 }) };
        if (lost) return problem(502, "bad_gateway");
        return {
          body: kitchenView({
            change_no: 9,
            orders: [ticket({ id: "o1" }), ticket({ id: "o2", table_label: "Table 7" })],
          }),
        };
      },
    });
    await screen.findByText("No orders to make.");
    click("Turn sound on");
    await screen.findByText("Connection lost. Trying again.");
    lost = false;
    await screen.findByRole("heading", { name: "Table 7" });
    expect(screen.queryByText("Connection lost. Trying again.")).toBeNull();
    await waitFor(() => expect(beeper.play).toHaveBeenCalledTimes(1));
    expect(seen.some((s) => s.search === "?since=5")).toBe(true);
  });

  it("says that the login ended", async () => {
    mount({ [LIVE]: problem(401, "unauthenticated") });
    expect(await screen.findByRole("button", { name: "Log in again" })).toBeDefined();
  });

  it("speaks the kitchen's language while the account has another", async () => {
    let locale: "kn" | "ta" = "kn";
    mount({
      [LIVE]: () => ({
        body: kitchenView({
          locale,
          orders: [
            ticket({
              id: "o1",
              lines: [dish({ names: { en: { name: "Masala Dosa" }, kn: { name: "ದೋಸೆ" } } })],
            }),
          ],
        }),
      }),
    });
    const heading = await screen.findByRole("heading", { level: 1, name: "ಅಡುಗೆಮನೆ" });
    expect(screen.getByText("1 × ದೋಸೆ")).toBeDefined();
    expect(heading.closest("[lang]")?.getAttribute("lang")).toBe("kn");
    expect(document.documentElement.lang).toBe("en");
    locale = "ta";
    await screen.findByRole("heading", { level: 1, name: "சமையலறை" });
  });

  it("falls back to English", async () => {
    mount({
      [LIVE]: {
        body: kitchenView({ locale: "hi", orders: [ticket({ id: "o1" })] }),
      },
    });
    expect(await screen.findByText("1 × Masala Dosa")).toBeDefined();
  });

  it("shows a 200-character note in full", async () => {
    const note = "x".repeat(200);
    mount({ [LIVE]: one(dish({ note })) });
    expect((await screen.findByText(note, { exact: false })).textContent).toContain(note);
  });

  it("one sound for a new order, one for a cancelled dish, none for its own taps", async () => {
    let orders = [ticket({ id: "o1" })];
    let change = 1;
    const { beeper } = mount({
      [LIVE]: () => ({ body: kitchenView({ change_no: change, orders }) }),
      [MARK]: () => {
        orders = [ticket({ id: "o1", lines: [dish({ state: "being_made" })] })];
        change++;
        return { status: 204 };
      },
    });
    await screen.findByRole("heading", { name: "Table 4" });
    click("Turn sound on");
    expect(beeper.play).not.toHaveBeenCalled();
    click("Start: Masala Dosa");
    await screen.findByRole("button", { name: "Ready: Masala Dosa" });
    expect(beeper.play).not.toHaveBeenCalled();
    orders = [...orders, ticket({ id: "o2", table_label: "Table 7" })];
    change++;
    await waitFor(() => expect(beeper.play).toHaveBeenCalledTimes(1));
    orders = [
      ticket({ id: "o1", lines: [dish({ state: "cancelled" })] }),
      ticket({ id: "o2", table_label: "Table 7" }),
    ];
    change++;
    await waitFor(() => expect(beeper.play).toHaveBeenCalledTimes(2));
  });
});
