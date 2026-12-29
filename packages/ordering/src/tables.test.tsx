import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { sessionOf } from "@menuly/dashboard-shell/testing";
import { base, rid, tableId } from "./fixtures";
import { OrderingSettings } from "./OrderingSettings";
import { Tables } from "./Tables";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

type Handler = Parameters<typeof scripted>[0][string];

function mount(routes: Record<string, Handler>, screenToShow: React.ReactNode) {
  const { client, seen } = scripted({
    "GET /api/auth/session": sessionOf({ kind: "restaurant" }),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      {screenToShow}
    </AuthGate>,
    "/",
  );
  return () => seen.filter((s) => s.method !== "GET");
}

const click = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));
const change = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

const four = { id: tableId, label: "Table 4", url: "https://menuly.test/q/abc" };
const list = { [`GET ${base}/tables`]: { body: { tables: [four] } } };

const settings = {
  ordering_on: false,
  order_route: "staff_first",
  cancel_rule: "staff",
  tax_display_set: true,
  kitchen_locale: "en",
};
const SETTINGS = `GET ${base}/ordering-settings`;

describe("tables", () => {
  it("adds tables 1 to 12 in one step", async () => {
    const changes = mount(
      {
        [`GET ${base}/tables`]: { body: { tables: [] } },
        [`POST ${base}/tables`]: { status: 201, body: { tables: [] } },
      },
      <Tables rid={rid} api="restaurant" />,
    );
    await screen.findByText("No tables yet.");
    change("From number", "1");
    change("To number", "12");
    click("Add tables");
    await waitFor(() => expect(changes()).toHaveLength(1));
    const { labels } = changes()[0]?.body as { labels: string[] };
    expect(labels).toHaveLength(12);
    expect(labels[0]).toBe("Table 1");
    expect(labels[11]).toBe("Table 12");
  });

  it("adds no table without a first number", async () => {
    const changes = mount(
      { [`GET ${base}/tables`]: { body: { tables: [] } } },
      <Tables rid={rid} api="restaurant" />,
    );
    await screen.findByText("No tables yet.");
    change("To number", "12");
    click("Add tables");
    expect(await screen.findByRole("alert")).toBeDefined();
    change("From number", "0");
    click("Add tables");
    expect(changes()).toHaveLength(0);
  });

  it("downloads the QR as PNG and SVG", async () => {
    mount(list, <Tables rid={rid} api="restaurant" />);
    for (const format of ["png", "svg"]) {
      const link = await screen.findByRole("link", {
        name: `Download ${format.toUpperCase()} for Table 4`,
      });
      expect(link.getAttribute("href")).toBe(`${base}/tables/${tableId}/qr?format=${format}`);
      expect(link.hasAttribute("download")).toBe(true);
    }
  });

  it("shows the tables as a grid and the chosen one's QR with its actions", async () => {
    const five = {
      id: `${tableId.slice(0, -1)}5`,
      label: "Table 5",
      url: "https://menuly.test/q/def",
    };
    mount(
      { [`GET ${base}/tables`]: { body: { tables: [five, four] } } },
      <Tables rid={rid} api="restaurant" />,
    );
    const grid = await screen.findByRole("group", { name: "Tables and QR codes" });
    const tiles = within(grid).getAllByRole("button");
    expect(tiles.map((b) => b.textContent)).toEqual(["Table 4", "Table 5"]);
    expect(tiles[0]?.getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByRole("img", { name: "QR code of Table 4" })).toBeDefined();
    fireEvent.click(tiles[1] as HTMLElement);
    expect(tiles[1]?.getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByRole("img", { name: "QR code of Table 5" })).toBeDefined();
    expect(screen.getByRole("link", { name: "Download PNG for Table 5" })).toBeDefined();
    expect(screen.queryByRole("link", { name: "Download PNG for Table 4" })).toBeNull();
  });

  it("renames and removes a table, and says why an open one stays", async () => {
    const changes = mount(
      {
        ...list,
        [`PATCH ${base}/tables/${tableId}`]: problem(409, "label_taken"),
        [`DELETE ${base}/tables/${tableId}`]: problem(409, "table_in_use"),
      },
      <Tables rid={rid} api="restaurant" />,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Rename Table 4" }));
    change("New name for Table 4", "Table 5");
    click("Save name");
    await screen.findByText("Another table has this name.");
    click("Remove Table 4");
    expect(changes()).toHaveLength(1);
    click("Yes, remove Table 4");
    await screen.findByText("Close the table before removing it.");
    expect(changes().map((s) => s.method)).toEqual(["PATCH", "DELETE"]);
  });
});

describe("ordering settings", () => {
  it("says why ordering cannot be switched on", async () => {
    mount(
      { [SETTINGS]: { body: { ...settings, tax_display_set: false } } },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    const on = await screen.findByRole<HTMLInputElement>("checkbox", {
      name: "Take orders from tables",
    });
    expect(on.disabled).toBe(true);
    expect(
      screen.getByText(
        "To switch ordering on, first choose whether prices include tax, in Menu settings.",
      ),
    ).toBeDefined();
  });

  it("saves ordering and the route with what it read", async () => {
    const changes = mount(
      {
        [SETTINGS]: { body: settings },
        [`PUT ${base}/ordering-settings`]: {
          body: { ...settings, ordering_on: true, order_route: "kitchen" },
        },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    fireEvent.click(await screen.findByRole("checkbox", { name: "Take orders from tables" }));
    fireEvent.click(screen.getByRole("radio", { name: "Straight to the kitchen" }));
    click("Save ordering");
    await screen.findByText("Saved.");
    expect(changes()[0]?.body).toEqual({
      ordering_on: true,
      order_route: "kitchen",
      from: { ordering_on: false, order_route: "staff_first" },
    });
  });

  it("saves the cancel setting for whoever may set it", async () => {
    const changes = mount(
      {
        [SETTINGS]: { body: settings },
        [`PUT ${base}/ordering-settings/cancel-rule`]: {
          body: { ...settings, cancel_rule: "managers" },
        },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    fireEvent.click(await screen.findByRole("radio", { name: "Only Owner and Managers" }));
    click("Save cancel setting");
    await screen.findByText("Saved.");
    expect(changes()[0]?.body).toEqual({ cancel_rule: "managers", from: "staff" });
  });

  it("only shows the cancel setting to someone who may not set it", async () => {
    mount(
      { [SETTINGS]: { body: settings } },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule={false} />,
    );
    await screen.findByText("Any Staff member");
    expect(screen.queryByRole("button", { name: "Save cancel setting" })).toBeNull();
  });

  const takeOrders = () =>
    screen.getByRole<HTMLInputElement>("checkbox", { name: "Take orders from tables" });
  const toKitchen = () =>
    screen.getByRole<HTMLInputElement>("radio", { name: "Straight to the kitchen" });

  it("says Not saved yet beside Save ordering until the change is saved or put back", async () => {
    mount(
      {
        [SETTINGS]: { body: settings },
        [`PUT ${base}/ordering-settings`]: { body: { ...settings, ordering_on: true } },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    await screen.findByRole("checkbox", { name: "Take orders from tables" });
    expect(screen.queryByText("Not saved yet")).toBeNull();
    fireEvent.click(takeOrders());
    const note = screen.getByText("Not saved yet");
    const save = screen.getByRole("button", { name: "Save ordering" });
    expect(note.parentElement).toBe(save.parentElement);
    fireEvent.click(takeOrders());
    expect(screen.queryByText("Not saved yet")).toBeNull();
    fireEvent.click(toKitchen());
    expect(screen.getByText("Not saved yet")).toBeDefined();
    fireEvent.click(screen.getByRole("radio", { name: "Staff confirm first" }));
    fireEvent.click(takeOrders());
    click("Save ordering");
    await screen.findByText("Saved.");
    expect(screen.queryByText("Not saved yet")).toBeNull();
  });

  it("keeps an unsaved ordering change when the cancel setting is saved", async () => {
    mount(
      {
        [SETTINGS]: { body: settings },
        [`PUT ${base}/ordering-settings/cancel-rule`]: {
          body: { ...settings, cancel_rule: "managers" },
        },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    await screen.findByRole("checkbox", { name: "Take orders from tables" });
    fireEvent.click(takeOrders());
    fireEvent.click(toKitchen());
    fireEvent.click(screen.getByRole("radio", { name: "Only Owner and Managers" }));
    click("Save cancel setting");
    await screen.findByText("Saved.");
    expect(takeOrders().checked).toBe(true);
    expect(toKitchen().checked).toBe(true);
    expect(screen.getByText("Not saved yet")).toBeDefined();
  });

  it("keeps an unsaved cancel setting when ordering is saved", async () => {
    mount(
      {
        [SETTINGS]: { body: settings },
        [`PUT ${base}/ordering-settings`]: { body: { ...settings, ordering_on: true } },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    await screen.findByRole("checkbox", { name: "Take orders from tables" });
    const managers = () =>
      screen.getByRole<HTMLInputElement>("radio", { name: "Only Owner and Managers" });
    fireEvent.click(managers());
    fireEvent.click(takeOrders());
    click("Save ordering");
    await screen.findByText("Saved.");
    expect(managers().checked).toBe(true);
  });

  it("follows the server again once a choice is put back", async () => {
    mount(
      {
        [SETTINGS]: { body: settings },
        // Meanwhile a colleague switched ordering on.
        [`PUT ${base}/ordering-settings/cancel-rule`]: {
          body: { ...settings, ordering_on: true, cancel_rule: "managers" },
        },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    await screen.findByRole("checkbox", { name: "Take orders from tables" });
    fireEvent.click(takeOrders());
    fireEvent.click(takeOrders());
    fireEvent.click(screen.getByRole("radio", { name: "Only Owner and Managers" }));
    click("Save cancel setting");
    await screen.findByText("Saved.");
    expect(takeOrders().checked).toBe(true);
    expect(screen.queryByText("Not saved yet")).toBeNull();
  });
});

describe("the kitchen's language", () => {
  const KITCHEN = `PUT ${base}/ordering-settings/kitchen-locale`;
  const radio = (name: string) => screen.getByRole<HTMLInputElement>("radio", { name });

  it.each([
    ["restaurant", base],
    ["admin", `/api/admin/restaurants/${rid}`],
  ] as const)("saves it on the %s dashboard", async (api, at) => {
    const changes = mount(
      {
        [`GET ${at}/ordering-settings`]: { body: settings },
        [`PUT ${at}/ordering-settings/kitchen-locale`]: {
          body: { ...settings, kitchen_locale: "kn" },
        },
      },
      <OrderingSettings rid={rid} api={api} canSetCancelRule />,
    );
    await screen.findByRole("group", { name: "Kitchen language" });
    for (const name of ["English", "ಕನ್ನಡ", "हिन्दी", "தமிழ்"]) radio(name);
    fireEvent.click(radio("ಕನ್ನಡ"));
    click("Save kitchen language");
    await screen.findByText("Saved.");
    expect(changes()[0]?.body).toEqual({ kitchen_locale: "kn", from: "en" });
    expect(radio("ಕನ್ನಡ").checked).toBe(true);
  });

  it("keeps the other unsaved choices", async () => {
    mount(
      {
        [SETTINGS]: { body: settings },
        [KITCHEN]: { body: { ...settings, kitchen_locale: "ta" } },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    fireEvent.click(await screen.findByRole("radio", { name: "Only Owner and Managers" }));
    fireEvent.click(radio("Straight to the kitchen"));
    fireEvent.click(radio("தமிழ்"));
    click("Save kitchen language");
    await screen.findByText("Saved.");
    expect(radio("Only Owner and Managers").checked).toBe(true);
    expect(radio("Straight to the kitchen").checked).toBe(true);
  });

  it("tells that someone else changed it", async () => {
    let changed = false;
    mount(
      {
        [SETTINGS]: () => ({ body: { ...settings, kitchen_locale: changed ? "hi" : "en" } }),
        [KITCHEN]: () => {
          changed = true;
          return problem(409, "version_conflict");
        },
      },
      <OrderingSettings rid={rid} api="restaurant" canSetCancelRule />,
    );
    fireEvent.click(await screen.findByRole("radio", { name: "ಕನ್ನಡ" }));
    click("Save kitchen language");
    await screen.findByRole("alert");
    expect(radio("हिन्दी").checked).toBe(true);
  });

  it("is locked for the team without a request", async () => {
    mount(
      { [`GET /api/admin/restaurants/${rid}/ordering-settings`]: { body: settings } },
      <OrderingSettings rid={rid} api="admin" canSetCancelRule locked />,
    );
    const save = await screen.findByRole("button", { name: "Save kitchen language" });
    expect((save.closest("fieldset") as HTMLFieldSetElement).disabled).toBe(true);
  });
});
