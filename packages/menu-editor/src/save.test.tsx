import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { MenuScreen } from "./MenuScreen";
import { MenuSettings } from "./MenuSettings";
import { QuickScreen } from "./QuickScreen";
import { renderForm } from "./testForm";
import type { Routes } from "./testForm";
import { adminBase, adminSession, base, item, menu, rid } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const ADMIN_CAPS = [
  "restaurants.draft.edit",
  "restaurants.visibility.update",
  "restaurants.price.update",
  "restaurants.availability.update",
  "restaurants.unavailable_rule.update",
  "restaurants.tax_display.update",
  "restaurants.change_requests.record",
];

const NONE: Reply = { body: { change_requests: [] } };
const RECORD = {
  id: "00000000-0000-0000-0000-0000000000c1",
  asked_by: "Test Owner",
  asked_via: "phone",
  asked_at: "2026-12-23T04:30:00Z",
  note: "Raise the dosa price",
  recorded_at: "2026-12-23T04:31:00Z",
  expires_at: "2999-12-24T04:31:00Z",
};
const current = `GET ${adminBase}/change-requests/current`;

// The dosa's open version with the given diet state.
function menuWithDietary(state: string) {
  const m = menu();
  const draft = m.categories[0]?.items[0]?.draft as { dietary_state: string };
  draft.dietary_state = state;
  return m;
}

const saved = (s: { body: unknown }) => ({
  body: {
    revision_id: "r",
    revision_no: 2,
    version: 2,
    state: "approved",
    content: (s.body as { content: object }).content,
    provenance: {},
    dietary_state: "confirmed",
  },
});

describe("the restaurant's one Save", () => {
  it("the Owner sees one Save button and no draft or approve button", async () => {
    renderForm({}, { itemId: item.dosa });
    expect(await screen.findAllByRole("button", { name: "Save" })).toHaveLength(1);
    expect(screen.queryByRole("button", { name: /draft|approve|submit/i })).toBeNull();
  });

  it("after Save it says the menu is not live yet", async () => {
    renderForm({ [`POST ${base}/items/${item.dosa}/revisions`]: saved }, { itemId: item.dosa });
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved. The menu is not live yet.")).toBeDefined();
  });

  it("after Save on a live menu it says diners see it within a minute", async () => {
    renderForm(
      { [`POST ${base}/items/${item.dosa}/revisions`]: saved },
      { itemId: item.dosa, menuBody: menu({ onboarding: "ended", live_state: "live" }) },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved. Diners see it within a minute.")).toBeDefined();
  });

  it("after Save on a paused restaurant it says diners see it when the menu is back", async () => {
    renderForm(
      { [`POST ${base}/items/${item.dosa}/revisions`]: saved },
      { itemId: item.dosa, menuBody: menu({ onboarding: "ended", live_state: "paused" }) },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved. Diners see it when the menu is back.")).toBeDefined();
  });

  it("a stale save keeps the typed text and explains", async () => {
    let reads = 0;
    renderForm(
      {
        [`GET ${base}/menu`]: () => {
          reads += 1;
          return { body: menu() };
        },
        [`POST ${base}/items/${item.dosa}/revisions`]: problem(409, "version_conflict"),
      },
      { itemId: item.dosa },
    );
    fireEvent.change(await screen.findByLabelText("Description"), {
      target: { value: "Crisp, with chutney" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText(/What you typed is still here/)).toBeDefined();
    expect((screen.getByLabelText("Description") as HTMLTextAreaElement).value).toBe(
      "Crisp, with chutney",
    );
    expect(reads).toBe(1);
    fireEvent.click(screen.getByRole("button", { name: "Load the latest version" }));
    await waitFor(() => expect(reads).toBe(2));
  });

  it("details entered by Menuly show a tick to confirm them", async () => {
    const seen = renderForm(
      { [`POST ${base}/items/${item.dosa}/revisions`]: saved },
      { itemId: item.dosa, menuBody: menuWithDietary("needed") },
    );
    fireEvent.click(await screen.findByRole("checkbox", { name: /I have checked the diet/ }));
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Saved. The menu is not live yet.");
    const post = seen.find((s) => s.method === "POST");
    expect((post?.body as { dietary_confirmed?: boolean }).dietary_confirmed).toBe(true);
  });

  it('an unconfirmed detail reads "Not provided"', async () => {
    renderForm({}, { itemId: item.dosa, menuBody: menuWithDietary("needed") });
    expect(await screen.findByText(/customers see them as “Not provided”/)).toBeDefined();
  });
});

describe("the team's changes", () => {
  const ended = () => menu({ onboarding: "ended" });
  const form = (routes: Routes, menuBody: unknown) =>
    renderForm(routes, {
      itemId: item.dosa,
      api: "admin",
      caps: ADMIN_CAPS,
      menuBody,
    });

  it("after onboarding the form is locked until a request is recorded", async () => {
    const seen = form(
      {
        [current]: NONE,
        [`POST ${adminBase}/change-requests`]: { status: 201, body: RECORD },
        [`POST ${adminBase}/items/${item.dosa}/revisions`]: saved,
      },
      ended(),
    );
    const save = await screen.findByRole("button", { name: "Save" });
    expect((await screen.findByLabelText("Who asked")) as HTMLInputElement).toBeDefined();
    expect(save.matches(":disabled")).toBe(true);
    fireEvent.change(screen.getByLabelText("Who asked"), { target: { value: "Test Owner" } });
    fireEvent.change(screen.getByLabelText("When they asked (India time)"), {
      target: { value: "2026-12-23T10:00" },
    });
    fireEvent.change(screen.getByLabelText("Call note"), {
      target: { value: "Raise the dosa price" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Record the request" }));
    await waitFor(() => expect(save.matches(":disabled")).toBe(false));
    expect(seen.find((s) => s.path.endsWith("/change-requests"))?.body).toEqual({
      asked_by: "Test Owner",
      asked_via: "phone",
      asked_at: "2026-12-23T04:30:00Z",
      note: "Raise the dosa price",
    });
    fireEvent.click(save);
    await waitFor(() => expect(seen.some((s) => s.path.endsWith("/revisions"))).toBe(true));
    expect(seen.find((s) => s.path.endsWith("/revisions"))?.changeRequest).toBe(RECORD.id);
  });

  it("the bar shows who asked and until when the request can be used, and offers a new one", async () => {
    form({ [current]: { body: { change_requests: [RECORD] } } }, ended());
    expect(
      await screen.findByText(/Asked by Test Owner\. Can be used until 24 Dec 2999, 10:01\./),
    ).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Record a new request" }));
    expect(screen.getByLabelText("Who asked")).toBeDefined();
  });

  it("while an approval waits, editing is off and says why", async () => {
    form({}, menu({ onboarding: "waiting" }));
    expect(
      await screen.findByText(/waiting for the restaurant's approval, so it cannot be changed/),
    ).toBeDefined();
    expect(screen.getByRole("button", { name: "Save" }).matches(":disabled")).toBe(true);
  });

  function screenAt(element: "menu" | "quick" | "settings", routes: Routes) {
    const { client, seen } = scripted({
      "GET /api/auth/session": adminSession(ADMIN_CAPS),
      [`GET ${adminBase}/menu`]: { body: ended() },
      [current]: NONE,
      ...routes,
    });
    const Screen = {
      menu: <MenuScreen rid={rid} api="admin" itemPath={(i) => `/menu/${i}`} />,
      quick: <QuickScreen rid={rid} api="admin" />,
      settings: <MenuSettings rid={rid} api="admin" />,
    }[element];
    renderAt(
      <AuthGate app="admin" client={client}>
        {Screen}
      </AuthGate>,
      "/",
    );
    return seen;
  }

  it("Hide works without a request", async () => {
    const seen = screenAt("menu", {
      [`PUT ${adminBase}/categories/${menu().categories[0]?.id}/visibility`]: { body: {} },
    });
    const hide = await screen.findByRole("button", { name: "Hide Breakfast" });
    await screen.findByLabelText("Who asked");
    expect(hide.matches(":disabled")).toBe(false);
    expect(screen.getByRole("button", { name: "Rename Breakfast" }).matches(":disabled")).toBe(
      true,
    );
    fireEvent.click(hide);
    await waitFor(() => expect(seen.some((s) => s.method === "PUT")).toBe(true));
    expect(seen.find((s) => s.method === "PUT")?.changeRequest).toBeNull();
  });

  it("the quick screen uses the same bar and leaves only hiding on", async () => {
    screenAt("quick", {});
    await screen.findByLabelText("Who asked");
    const available = screen.getAllByRole("button", { name: /Masala Dosa/ });
    const on = available
      .filter((b) => !b.matches(":disabled"))
      .map((b) => b.getAttribute("aria-label"));
    expect(on).toEqual(["Hide Masala Dosa"]);
  });

  it("the settings use the same bar and still allow hiding sold-out dishes", async () => {
    screenAt("settings", {});
    await screen.findByLabelText("Who asked");
    const [tax, rule] = screen.getAllByRole("button", { name: /save/i });
    expect(tax?.matches(":disabled")).toBe(true);
    expect(rule?.matches(":disabled")).toBe(false);
  });
});
