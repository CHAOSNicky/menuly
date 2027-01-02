import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { OTHER, RID, TEAM_CAPS, detailRoutes, mount, setup } from "./testkit";

setup();

const CAPS = [...TEAM_CAPS, "review.request.send", "translation.review"];
const ADMIN = `/api/admin/restaurants/${RID}`;
const APPROVAL = "00000000-0000-0000-0000-000000000701";
const PATH = `/restaurants/${RID}`;

const menuRead = (onboarding: string) => ({
  body: {
    onboarding,
    settings: {
      tax_display: "not_specified",
      unavailable_default: "hide",
      search_indexable: true,
      version: 1,
    },
    categories: [],
  },
});

const current = {
  body: { id: APPROVAL, version: 2, assigned_to: null, sent_at: "2026-12-23T04:00:00Z" },
};

describe("sending the menu for approval", () => {
  it("Send says how many translations are unchecked", async () => {
    const seen = mount(
      CAPS,
      {
        ...detailRoutes(),
        [`GET ${ADMIN}/menu`]: menuRead("open"),
        [`POST ${ADMIN}/onboarding-approvals`]: {
          status: 201,
          body: { unchecked_translations: 3 },
        },
      },
      PATH,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Send the menu for approval" }));
    expect(
      await screen.findByText("3 translations are not checked and were left out."),
    ).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({});
  });

  it("Cancel the request asks first and uses the approval's version", async () => {
    const seen = mount(
      CAPS,
      {
        ...detailRoutes(),
        [`GET ${ADMIN}/menu`]: menuRead("waiting"),
        [`GET ${ADMIN}/onboarding-approvals/current`]: current,
        [`POST ${ADMIN}/onboarding-approvals/${APPROVAL}/cancel`]: { status: 204 },
      },
      PATH,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Cancel the request" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, cancel" }));
    await waitFor(() => expect(seen.some((s) => s.path.endsWith("/cancel"))).toBe(true));
    expect(seen.find((s) => s.path.endsWith("/cancel"))?.body).toEqual({ version: 2 });
  });

  it("the person in charge can be changed", async () => {
    const seen = mount(
      CAPS,
      {
        ...detailRoutes(),
        [`GET ${ADMIN}/menu`]: menuRead("waiting"),
        [`GET ${ADMIN}/onboarding-approvals/current`]: current,
        [`PUT ${ADMIN}/onboarding-approvals/${APPROVAL}/assignee`]: { body: {} },
      },
      PATH,
    );
    const person = await screen.findByLabelText("Person in charge");
    await screen.findByRole("option", { name: /./, selected: false }).catch(() => undefined);
    fireEvent.change(person, { target: { value: OTHER } });
    fireEvent.click(screen.getByRole("button", { name: "Change the person" }));
    expect(await screen.findByText("Saved.")).toBeDefined();
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({ assigned_to: OTHER, version: 2 });
  });

  it("an empty menu is refused with its reason", async () => {
    mount(
      CAPS,
      {
        ...detailRoutes(),
        [`GET ${ADMIN}/menu`]: menuRead("open"),
        [`POST ${ADMIN}/onboarding-approvals`]: problem(409, "menu_empty"),
      },
      PATH,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Send the menu for approval" }));
    expect(await screen.findByText(/No dish would show on the menu: add one/)).toBeDefined();
  });

  it("a dish that has to be saved again first is refused with its reason", async () => {
    mount(
      CAPS,
      {
        ...detailRoutes(),
        [`GET ${ADMIN}/menu`]: menuRead("open"),
        [`POST ${ADMIN}/onboarding-approvals`]: problem(409, "draft_save_again"),
      },
      PATH,
    );
    fireEvent.click(await screen.findByRole("button", { name: "Send the menu for approval" }));
    expect(await screen.findByText(/A dish has to be saved again first/)).toBeDefined();
  });

  it("the queue shows the request and links to the restaurant", async () => {
    mount(
      [...CAPS, "content.review"],
      {
        "GET /api/admin/review-requests": {
          body: {
            review_requests: [
              {
                id: APPROVAL,
                title: "Menu",
                state: "sent_to_owner",
                kind: "onboarding",
                locale: null,
                restaurant_id: RID,
                restaurant_name: "E2E Cafe",
                assignee_name: null,
                sent_at: null,
                pending_count: 2,
                approved_count: 0,
                changes_requested_count: 0,
              },
            ],
          },
        },
      },
      "/reviews",
    );
    const link = await screen.findByRole("link", { name: "Menu" });
    expect(link.getAttribute("href")).toBe(`/restaurants/${RID}`);
  });

  const sheetRoutes = (onboarding: string) => ({
    [`GET ${ADMIN}/menu`]: menuRead(onboarding),
    [`GET ${ADMIN}/languages`]: {
      body: {
        languages: (["kn", "hi", "ta"] as const).map((locale) => ({
          locale,
          enabled: locale === "kn",
          total: 0,
          approved: 0,
          outdated: 0,
          waiting: 0,
          missing: 0,
        })),
      },
    },
    [`GET ${ADMIN}/translations/kn`]: { body: { waiting_for_english: 0, rows: [] } },
    [`GET ${ADMIN}/translations/hi`]: { body: { waiting_for_english: 0, rows: [] } },
    [`GET ${ADMIN}/change-requests/current`]: { body: { change_requests: [] } },
  });

  it("before onboarding ends the translation sheet offers only the picked languages", async () => {
    mount(CAPS, sheetRoutes("open"), `${PATH}/translations/hi`);
    expect(await screen.findByText("This language is not picked for the menu yet.")).toBeDefined();
    expect(screen.getByRole("link", { name: "Pick the languages" }).getAttribute("href")).toBe(
      `${PATH}/languages`,
    );
    expect(screen.queryByRole("link", { name: "Tamil" })).toBeNull();
  });

  it("after onboarding the translation sheet uses the request bar of the menu screens", async () => {
    mount(
      [...CAPS, "restaurants.change_requests.record"],
      sheetRoutes("ended"),
      `${PATH}/translations/kn`,
    );
    expect(await screen.findByLabelText("Who asked")).toBeDefined();
  });
});
