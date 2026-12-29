import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { adminBase, menu, mount, rid, subscription } from "./fixtures";
import { RestaurantStanding } from "./RestaurantStanding";
import { VersionsSection } from "./VersionsSection";

configure({ asyncUtilTimeout: 4000 });
beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const version = (no: number, over: object = {}) => ({
  version_no: no,
  kind: "save",
  published_at: "2026-12-29T08:40:00Z",
  actor_name: "Asha",
  by_team: false,
  on_request: false,
  restored_from: null,
  live: false,
  changes: {
    items_added: 0,
    items_changed: 1,
    items_removed: 0,
    photos_changed: 0,
    categories_added: 0,
    categories_changed: 0,
    categories_removed: 0,
    branding_changed: false,
    translations_changed: false,
  },
  ...over,
});

const LIST = `GET ${adminBase}/publications`;
const list = {
  body: {
    versions: [
      version(2, { live: true }),
      version(1, { kind: "first", by_team: true, on_request: true, actor_name: "Ravi" }),
    ],
    current: 2,
    next_before: null,
  },
};
const request = {
  body: {
    change_requests: [
      {
        id: "00000000-0000-0000-0000-000000000077",
        asked_by: "Asha",
        asked_via: "phone",
        asked_at: "2026-12-29T08:00:00Z",
        note: "Call",
        screenshot_asset_id: null,
        created_at: "2026-12-29T08:00:00Z",
        expires_at: "2999-01-01T00:00:00Z",
      },
    ],
  },
};
const TEAM = { internal: ["publishing.rollback"] };

describe("menu versions", () => {
  it("says who, when and what, and shows a preview", async () => {
    mount(
      <VersionsSection rid={rid} />,
      {
        [LIST]: list,
        [`GET ${adminBase}/publications/1/preview`]: { body: { version_no: 1, menu } },
      },
      TEAM,
    );
    expect(await screen.findByRole("heading", { name: /^Version 2/ })).toBeDefined();
    expect(screen.getByText("Dishes changed: 1")).toBeDefined();
    expect(screen.getByText("First publication")).toBeDefined();
    expect(screen.getByText(/Menuly team: Ravi · At the restaurant's request/)).toBeDefined();
    expect(screen.getByText(/29 Dec 2026, 14:10 · Asha/)).toBeDefined();
    expect(screen.queryByRole("button", { name: "Go back to this version: 2" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "See version 1" }));
    expect(await screen.findByRole("region", { name: "Preview" })).toBeDefined();
  });

  it("asks once more and names the recorded request", async () => {
    const seen = mount(
      <VersionsSection rid={rid} />,
      {
        [LIST]: list,
        [`GET ${adminBase}/change-requests/current`]: request,
        [`POST ${adminBase}/publications/1/restore`]: { status: 202 },
      },
      TEAM,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Go back to this version: 1" }));
    expect(screen.getByRole("heading", { name: "Go back to this version?" })).toBeDefined();
    expect(
      screen.getByText(
        "The menu and the dashboard go back to 29 Dec 2026, 14:10. Today's prices, sold-out marks and hidden dishes stay.",
      ),
    ).toBeDefined();
    await screen.findByText(/Asked by Asha/);
    fireEvent.click(screen.getByRole("button", { name: "Go back" }));
    expect(await screen.findByText(/The menu went back/)).toBeDefined();
    const post = seen.find((s) => s.method === "POST");
    expect(post?.body).toEqual({ current: 2 });
    expect(post?.changeRequest).toBe("00000000-0000-0000-0000-000000000077");
  });

  it("reads the list again after a newer version appeared", async () => {
    const seen = mount(
      <VersionsSection rid={rid} />,
      {
        [LIST]: list,
        [`GET ${adminBase}/change-requests/current`]: request,
        [`POST ${adminBase}/publications/1/restore`]: problem(409, "version_conflict"),
      },
      TEAM,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Go back to this version: 1" }));
    await screen.findByText(/Asked by Asha/);
    fireEvent.click(screen.getByRole("button", { name: "Go back" }));
    expect(await screen.findByText(/The menu changed meanwhile/)).toBeDefined();
    await waitFor(() =>
      expect(seen.filter((s) => s.path === `${adminBase}/publications`)).toHaveLength(2),
    );
  });

  const goBack = () =>
    screen.getByRole("button", { name: "Go back to this version: 1" }) as HTMLButtonElement;
  const open = async (
    routes: Parameters<typeof mount>[1],
    list_: Parameters<typeof mount>[1][string] = list,
  ) => {
    const seen = mount(
      <VersionsSection rid={rid} />,
      { [LIST]: list_, [`GET ${adminBase}/change-requests/current`]: request, ...routes },
      TEAM,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Go back to this version: 1" }));
    await screen.findByText(/Asked by Asha/);
    return seen;
  };
  const RESTORE = `POST ${adminBase}/publications/1/restore`;
  const confirm = () => fireEvent.click(screen.getByRole("button", { name: "Go back" }));

  it("cannot be sent twice, and says the result", async () => {
    let answer: (reply: { status: number }) => void = () => undefined;
    const seen = await open({
      [RESTORE]: () =>
        new Promise<{ status: number }>((resolve) => {
          answer = resolve;
        }),
    });
    confirm();
    await screen.findByRole("status");
    const enabled = screen.getAllByRole("button").filter((b) => !b.matches(":disabled"));
    expect(enabled.map((b) => b.textContent)).toEqual([]);
    fireEvent.click(goBack());
    fireEvent.click(screen.getByRole("button", { name: "See version 1" }));
    answer({ status: 202 });
    const done = await screen.findByText(/The menu went back/);
    await waitFor(() => expect(document.activeElement).toBe(done));
    expect(seen.filter((s) => s.method === "POST")).toHaveLength(1);
  });

  it("reads the list again by itself after no answer, and offers to reload it", async () => {
    const seen = await open({
      [RESTORE]: () => {
        throw new Error("no answer");
      },
    });
    confirm();
    expect(await screen.findByText(/No answer yet/)).toBeDefined();
    const lists = () => seen.filter((s) => s.path === `${adminBase}/publications`).length;
    await waitFor(() => expect(lists()).toBe(2));
    fireEvent.click(screen.getByRole("button", { name: "Reload the list" }));
    await waitFor(() => expect(lists()).toBe(3));
    expect(screen.queryByRole("heading", { name: "Go back to this version?" })).toBeNull();
  });

  it("says when reading the list again fails", async () => {
    let reads = 0;
    await open(
      {
        [RESTORE]: () => {
          throw new Error("no answer");
        },
      },
      () => (++reads === 1 ? list : problem(500, "internal")),
    );
    confirm();
    expect(await screen.findByText("The versions could not be loaded.")).toBeDefined();
  });

  it("gives up waiting after three minutes", async () => {
    const timeout = vi.spyOn(AbortSignal, "timeout").mockImplementation((ms) => {
      expect(ms).toBe(180_000);
      const wait = new AbortController();
      setTimeout(() => wait.abort(), 20);
      return wait.signal;
    });
    await open({ [RESTORE]: () => new Promise<never>(() => undefined) });
    confirm();
    expect(await screen.findByText(/No answer yet/)).toBeDefined();
    timeout.mockRestore();
  });

  it("says that a review is open and keeps the question", async () => {
    await open({ [RESTORE]: problem(409, "in_open_review") });
    confirm();
    expect(await screen.findByText(en["publishing.versions.error.in_open_review"])).toBeDefined();
    expect(screen.getByRole("heading", { name: "Go back to this version?" })).toBeDefined();
  });

  it("moves to the question and back to its button", async () => {
    await open({});
    const question = screen.getByRole("alertdialog", { name: "Go back to this version?" });
    expect(document.activeElement).toBe(question);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(document.activeElement).toBe(goBack());
  });

  it("shows an empty and a failed list", async () => {
    mount(
      <VersionsSection rid={rid} />,
      { [LIST]: { body: { versions: [], current: 0, next_before: null } } },
      TEAM,
    );
    expect(await screen.findByText("This menu was never published.")).toBeDefined();
    cleanup();
    mount(<VersionsSection rid={rid} />, { [LIST]: problem(500, "internal") }, TEAM);
    expect(await screen.findByText("The versions could not be loaded.")).toBeDefined();
  });
});

const SUB = `GET ${adminBase}/subscription`;
const CAPS = ["menu.pause", "menu.reactivate", "billing.records.view", "billing.records.manage"];
const standingFor = (test = false) => (
  <RestaurantStanding
    rid={rid}
    name="E2E Cafe"
    test={test}
    churned={false}
    capabilities={CAPS}
    onChanged={() => undefined}
  />
);

describe("pause and subscription", () => {
  it("asks for a reason before pausing and keeps it after a refusal", async () => {
    const seen = mount(
      standingFor(),
      { [SUB]: subscription(), [`POST ${adminBase}/menu-pause`]: problem(500, "internal") },
      { internal: CAPS },
    );
    const pause = await screen.findByRole("button", { name: "Pause the menu" });
    fireEvent.click(pause);
    expect(screen.getByText("Write a reason of up to 500 characters.")).toBeDefined();
    expect(seen.some((s) => s.method === "POST")).toBe(false);
    const reason = screen.getAllByLabelText(
      "Reason (only Menuly sees it)",
    )[0] as HTMLTextAreaElement;
    fireEvent.change(reason, { target: { value: "Test" } });
    fireEvent.click(pause);
    expect(await screen.findByText("Something went wrong. Try again.")).toBeDefined();
    expect(reason.value).toBe("Test");
  });

  it("confirms the date paid until in words and sends the date seen", async () => {
    const seen = mount(
      standingFor(),
      {
        [SUB]: subscription({ paid_until: "2027-01-31", state: "active" }),
        [`PUT ${adminBase}/subscription`]: { status: 204 },
      },
      { internal: CAPS },
    );
    fireEvent.change(await screen.findByLabelText("Paid up to and including"), {
      target: { value: "2027-03-31" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Record the date" }));
    expect(
      screen.getByText("Record this restaurant as paid up to and including 31 Mar 2027?"),
    ).toBeDefined();
    expect(seen.some((s) => s.method === "PUT")).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Yes, record it" }));
    expect(await screen.findByText("Recorded.")).toBeDefined();
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      paid_until: "2027-03-31",
      from: "2027-01-31",
    });
  });

  it("says why a date is refused and keeps it", async () => {
    mount(
      standingFor(),
      { [SUB]: subscription(), [`PUT ${adminBase}/subscription`]: problem(422, "date_too_late") },
      { internal: CAPS },
    );
    const field = (await screen.findByLabelText("Paid up to and including")) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "2030-01-01" } });
    fireEvent.click(screen.getByRole("button", { name: "Record the date" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, record it" }));
    expect(await screen.findByText("Choose a day at most 400 days ahead.")).toBeDefined();
    expect(field.value).toBe("2030-01-01");
  });

  const paused = { paused_by_menuly: true };

  it("resumes", async () => {
    const seen = mount(
      standingFor(),
      { [SUB]: subscription(paused), [`POST ${adminBase}/menu-resume`]: { status: 204 } },
      { internal: CAPS },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Resume the menu" }));
    const done = await screen.findByText(en["publishing.standing.resumed_done"]);
    await waitFor(() => expect(document.activeElement).toBe(done));
    expect(seen.some((s) => s.path === `${adminBase}/menu-resume`)).toBe(true);
  });

  it("shows Support that Menuly paused the menu, without actions", async () => {
    mount(
      <RestaurantStanding
        rid={rid}
        name="E2E Cafe"
        test
        churned={false}
        capabilities={["billing.records.view"]}
        onChanged={() => undefined}
      />,
      { [SUB]: subscription({ ...paused, state: "active", paid_until: "2027-03-01" }) },
      { internal: ["billing.records.view"] },
    );
    expect(await screen.findByText("Menuly has paused this menu.")).toBeDefined();
    expect(screen.queryAllByRole("button")).toHaveLength(0);
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it.each([
    ["trial_ended", null, false],
    ["trial_ended", "2027-02-27", true],
    ["lapsed", "2027-02-27", true],
  ])("says in %s with access to %s whether the menu stays paused", async (s, until, stays) => {
    mount(
      standingFor(),
      { [SUB]: subscription({ ...paused, state: s, access_ends_on: until }) },
      { internal: CAPS },
    );
    await screen.findByRole("button", { name: "Resume the menu" });
    expect(screen.queryByText(en["publishing.standing.still_paused"]) !== null).toBe(stays);
  });

  it("records that the restaurant left, and asks again after the reason is edited", async () => {
    const seen = mount(
      standingFor(),
      { [SUB]: subscription(), [`POST ${adminBase}/churn`]: { status: 204 } },
      { internal: CAPS },
    );
    const leave = await screen.findByRole("button", { name: "Record that it left" });
    const reason = screen.getAllByLabelText("Reason (only Menuly sees it)")[1] as HTMLElement;
    fireEvent.change(reason, { target: { value: "Closed" } });
    fireEvent.click(leave);
    const question = screen.getByRole("alertdialog", { name: "Record that E2E Cafe left Menuly?" });
    expect(document.activeElement).toBe(question);
    fireEvent.change(reason, { target: { value: "Closed down" } });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    fireEvent.click(leave);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(document.activeElement).toBe(leave);
    fireEvent.click(leave);
    fireEvent.click(screen.getByRole("button", { name: "Yes, record it" }));
    const done = await screen.findByText("Recorded.");
    await waitFor(() => expect(document.activeElement).toBe(done));
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({ reason: "Closed down" });
  });

  it("offers no pause and no second record once the restaurant has left", async () => {
    mount(
      <RestaurantStanding
        rid={rid}
        name="E2E Cafe"
        test={false}
        churned
        capabilities={CAPS}
        onChanged={() => undefined}
      />,
      { [SUB]: subscription() },
      { internal: CAPS },
    );
    expect(await screen.findByText(en["publishing.standing.churned"])).toBeDefined();
    expect(screen.queryByRole("button", { name: "Pause the menu" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Record that it left" })).toBeNull();
  });

  it("returns to the date's button after Cancel", async () => {
    mount(standingFor(), { [SUB]: subscription() }, { internal: CAPS });
    fireEvent.change(await screen.findByLabelText("Paid up to and including"), {
      target: { value: "2027-03-31" },
    });
    const record = screen.getByRole("button", { name: "Record the date" });
    fireEvent.click(record);
    expect(document.activeElement).toBe(screen.getByRole("alertdialog"));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(document.activeElement).toBe(record);
  });

  it("offers the end of the trial on a test restaurant only", async () => {
    mount(standingFor(), { [SUB]: subscription() }, { internal: CAPS });
    await screen.findByLabelText("Paid up to and including");
    expect(screen.queryByLabelText("New end of the trial (India time)")).toBeNull();
    cleanup();
    const seen = mount(
      standingFor(true),
      { [SUB]: subscription(), [`PUT ${adminBase}/subscription/trial-end`]: { status: 204 } },
      { internal: CAPS },
    );
    fireEvent.change(await screen.findByLabelText("New end of the trial (India time)"), {
      target: { value: "2027-01-01T10:00" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Move the end" }));
    expect(await screen.findByText("The end of the trial moved.")).toBeDefined();
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      ends_at: "2027-01-01T04:30:00Z",
    });
  });
});
