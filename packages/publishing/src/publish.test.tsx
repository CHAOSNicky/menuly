import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { base, menu, mount, rid, standing, subscription } from "./fixtures";
import { MenuState } from "./MenuState";
import { PublishScreen } from "./PublishScreen";

configure({ asyncUtilTimeout: 4000 });
beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const CURRENT = `GET ${base}/publications/current`;
const PREVIEW = `GET ${base}/publications/preview`;
const PUBLISH = `POST ${base}/publications`;
const SUB = `GET ${base}/subscription`;
const preview = (sha: string) => ({ body: { menu_sha256: sha.repeat(64), menu } });
const url = "https://e2e-cafe.example.test/";

const publishButton = () => screen.getByRole("button", { name: "Publish" }) as HTMLButtonElement;
// Publish may be pressed once the menu is drawn.
const drawn = () => waitFor(() => expect(publishButton().disabled).toBe(false));
const posts = (seen: { method: string; body: unknown }[]) =>
  seen.filter((s) => s.method === "POST").map((s) => s.body);
const later = () => new Promise((resolve) => setTimeout(resolve, 200));

const screenFor = (props: { pollMs?: number; slowMs?: number } = {}) => (
  <PublishScreen rid={rid} publicUrl={url} approvePath="/approve" {...props} />
);

describe("publish", () => {
  it("shows the menu and what is left out, and publishes what it showed", async () => {
    let sent = false;
    const seen = mount(
      screenFor({ pollMs: 20 }),
      {
        [CURRENT]: () =>
          standing(
            sent
              ? { state: "live" }
              : {
                  left_out: [{ item_id: "1", name: "Filter Coffee" }],
                  left_out_photos: 2,
                  left_out_branding: true,
                },
          ),
        [PREVIEW]: preview("a"),
        [PUBLISH]: () => {
          sent = true;
          return { status: 202 };
        },
      },
      { caps: ["content.approve"] },
    );
    expect(await screen.findByRole("region", { name: "Preview" })).toBeDefined();
    await drawn();
    expect(screen.getByRole("heading", { name: "Dishes not on the menu yet: 1" })).toBeDefined();
    expect(screen.getByText("Filter Coffee")).toBeDefined();
    expect(screen.getByText(/Dishes with such a photo: 2\./)).toBeDefined();
    expect(screen.getByText(/new name, logo and look/)).toBeDefined();
    expect(screen.getByText("Diners see your menu as soon as you publish it.")).toBeDefined();
    fireEvent.click(publishButton());
    expect(await screen.findByText("Your menu is live.")).toBeDefined();
    // The button is gone: the focus is on where the menu stands, not lost.
    expect(document.activeElement?.textContent).toContain("Your menu is live.");
    expect(document.activeElement).not.toBe(document.body);
    expect(screen.getByRole("link", { name: "Open your menu" }).getAttribute("href")).toBe(url);
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({ menu_sha256: "a".repeat(64) });
  });

  it("the button waits for the preview", async () => {
    mount(
      screenFor(),
      { [CURRENT]: standing(), [PREVIEW]: problem(500, "internal") },
      { caps: ["content.approve"] },
    );
    expect(await screen.findByRole("button", { name: "Try again" })).toBeDefined();
    expect((screen.getByRole("button", { name: "Publish" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
  });

  it("says when the menu changed meanwhile, shows it again and publishes what is shown", async () => {
    let sha = "a";
    const seen = mount(
      screenFor(),
      {
        [CURRENT]: standing(),
        [PREVIEW]: () => preview(sha),
        [PUBLISH]: () => {
          if (sha === "b") return { status: 202 };
          sha = "b";
          return problem(409, "content_changed");
        },
      },
      { caps: ["content.approve"] },
    );
    await screen.findByRole("region", { name: "Preview" });
    await drawn();
    fireEvent.click(publishButton());
    expect(await screen.findByText(/changed while you were looking/)).toBeDefined();
    await drawn();
    fireEvent.click(publishButton());
    await waitFor(() => expect(posts(seen)).toHaveLength(2));
    expect(posts(seen)).toEqual([{ menu_sha256: "a".repeat(64) }, { menu_sha256: "b".repeat(64) }]);
  });

  it("waits for the changed menu, and does not claim to show it when that fails", async () => {
    let reads = 0;
    let fail: (reply: ReturnType<typeof problem>) => void = () => undefined;
    mount(
      screenFor(),
      {
        [CURRENT]: standing(),
        [PREVIEW]: () =>
          ++reads === 1
            ? preview("a")
            : new Promise<ReturnType<typeof problem>>((resolve) => {
                fail = resolve;
              }),
        [PUBLISH]: problem(409, "content_changed"),
      },
      { caps: ["content.approve"] },
    );
    await screen.findByRole("region", { name: "Preview" });
    await drawn();
    fireEvent.click(publishButton());
    await waitFor(() => expect(reads).toBe(2));
    expect(publishButton().disabled).toBe(true);
    expect(screen.queryByRole("region", { name: "Preview" })).toBeNull();
    expect(screen.queryByText(/changed while you were looking/)).toBeNull();
    fail(problem(500, "internal"));
    expect(await screen.findByRole("button", { name: "Try again" })).toBeDefined();
    expect(publishButton().disabled).toBe(true);
    expect(screen.queryByText(/changed while you were looking/)).toBeNull();
  });

  it("says that the menu has no dish to publish", async () => {
    mount(
      screenFor(),
      { [CURRENT]: standing(), [PREVIEW]: preview("a"), [PUBLISH]: problem(422, "menu_empty") },
      { caps: ["content.approve"] },
    );
    await screen.findByRole("region", { name: "Preview" });
    await drawn();
    fireEvent.click(publishButton());
    expect((await screen.findByRole("alert")).textContent).toBe(en["publishing.publish.empty"]);
  });

  it.each([
    ["approval_waiting", { approval_waiting: true }, "Approve the menu"],
    ["already_published", { state: "live" }, "Open your menu"],
  ])("reads where the menu stands after %s", async (code, after, link) => {
    let sent = false;
    mount(
      screenFor(),
      {
        [CURRENT]: () => standing(sent ? after : {}),
        [PREVIEW]: preview("a"),
        [PUBLISH]: () => {
          sent = true;
          return problem(409, code);
        },
      },
      { caps: ["content.approve"] },
    );
    await screen.findByRole("region", { name: "Preview" });
    await drawn();
    fireEvent.click(publishButton());
    expect(await screen.findByRole("link", { name: link })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Publish" })).toBeNull();
  });

  it("points to the approval while Menuly's menu waits", async () => {
    mount(
      screenFor(),
      { [CURRENT]: standing({ approval_waiting: true }) },
      { caps: ["content.approve"] },
    );
    expect(await screen.findByRole("link", { name: "Approve the menu" })).toBeDefined();
    expect(screen.queryByRole("button", { name: "Publish" })).toBeNull();
  });
});

describe("where the menu stands", () => {
  const state = (slowMs = 60_000) => (
    <MenuState rid={rid} publicUrl={url} publishPath="/publish" pollMs={20} slowMs={slowMs} />
  );

  it("turns from going live into the link without a reload", async () => {
    let reads = 0;
    mount(state(), {
      [CURRENT]: () => standing({ state: ++reads > 2 ? "live" : "going_live", behind: reads < 3 }),
    });
    expect(
      await screen.findByText("Your menu is going live. This takes a few seconds."),
    ).toBeDefined();
    expect(await screen.findByRole("link", { name: "Open your menu" })).toBeDefined();
  });

  it("reads no more once the menu is live", async () => {
    let reads = 0;
    mount(state(), {
      [CURRENT]: () => standing({ state: ++reads > 2 ? "live" : "going_live" }),
    });
    await screen.findByRole("link", { name: "Open your menu" });
    const then = reads;
    await later();
    expect(reads).toBe(then);
  });

  it("reads no more after the page is left", async () => {
    let reads = 0;
    mount(state(), {
      [CURRENT]: () => {
        reads++;
        return standing({ state: "going_live" });
      },
    });
    await waitFor(() => expect(reads).toBeGreaterThan(1));
    cleanup();
    const then = reads;
    await later();
    expect(reads).toBe(then);
  });

  it("reads the subscription again when the menu goes live", async () => {
    let reads = 0;
    let live = false;
    mount(
      state(),
      {
        [CURRENT]: () => {
          live = ++reads > 2;
          return standing({ state: live ? "live" : "going_live" });
        },
        [SUB]: () =>
          subscription(live ? {} : { state: "not_started", trial_ends_on: null, pauses_on: null }),
      },
      { caps: ["billing.status.view"] },
    );
    expect(await screen.findByText("Your trial ends on 28 Jan 2027.")).toBeDefined();
  });

  it.each([
    ["in the trial", {}],
    ["after the trial and before the pause", { state: "trial_ended", trial_ends_on: "2027-01-27" }],
    ["in grace", { state: "grace", paid_until: "2027-01-20" }],
  ])("does not promise a pause while Menuly has paused the menu, %s", async (_, over) => {
    mount(
      state(),
      {
        [CURRENT]: standing({ state: "paused" }),
        [SUB]: subscription({ ...over, paused_by_menuly: true }),
      },
      { caps: ["billing.status.view"] },
    );
    expect(
      await screen.findByText(
        "From 28 Jan 2027 nothing can be changed any more. To go on, tell Menuly.",
      ),
    ).toBeDefined();
    expect(screen.queryByText(/menu pauses on/)).toBeNull();
  });

  it("says after a while that it takes longer than usual", async () => {
    mount(state(40), { [CURRENT]: standing({ state: "going_live", behind: true }) });
    expect(
      await screen.findByText(
        "It is taking longer than usual. Your menu is saved, and we keep trying.",
      ),
    ).toBeDefined();
  });

  it("says calmly that the last change is on its way", async () => {
    mount(state(), { [CURRENT]: standing({ state: "live", behind: true }) });
    expect(await screen.findByText("Your last change is on its way to your menu.")).toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("links to Publish while the menu is not published", async () => {
    mount(state(), { [CURRENT]: standing() });
    expect(await screen.findByRole("link", { name: "Publish your menu" })).toBeDefined();
  });

  it("shows Staff no dates and reads none", async () => {
    const seen = mount(state(), { [CURRENT]: standing({ state: "live" }) });
    await screen.findByText("Your menu is live.");
    expect(seen.some((s) => s.path.endsWith("/subscription"))).toBe(false);
  });

  it.each([
    [{}, "Your trial ends on 28 Jan 2027."],
    [
      {
        state: "trial_ended",
        trial_ends_on: "2026-12-01",
        pauses_on: "2026-12-01",
        access_ends_on: "2026-12-31",
      },
      "From 31 Dec 2026 you can no longer sign in to this restaurant.",
    ],
    [{ state: "active", paid_until: "2027-03-01" }, "Your subscription is paid until 1 Mar 2027."],
    [{ state: "grace", pauses_on: "2027-01-05" }, "Your menu pauses on 5 Jan 2027."],
  ])("shows the dates %j", async (over, line) => {
    mount(
      state(),
      { [CURRENT]: standing({ state: "live" }), [SUB]: subscription(over) },
      { caps: ["billing.status.view"] },
    );
    expect(await screen.findByText(line)).toBeDefined();
  });

  it("says that Menuly paused the menu and that it can still be changed", async () => {
    mount(
      state(),
      { [CURRENT]: standing({ state: "paused" }), [SUB]: subscription({ paused_by_menuly: true }) },
      { caps: ["billing.status.view"] },
    );
    expect(
      await screen.findByText("Menuly has paused your menu. You can still change it."),
    ).toBeDefined();
  });

  it("does not say that a read-only restaurant can change it", async () => {
    mount(
      <ReadOnlyContext.Provider value={true}>{state()}</ReadOnlyContext.Provider>,
      {
        [CURRENT]: standing({ state: "paused" }),
        [SUB]: subscription({ state: "trial_ended", paused_by_menuly: true }),
      },
      { caps: ["billing.status.view"] },
    );
    expect(await screen.findByText("Menuly has paused your menu.")).toBeDefined();
    expect(screen.queryByText(/still change it/)).toBeNull();
    expect(screen.getByText("Your trial ended on 28 Jan 2027.")).toBeDefined();
  });
});
