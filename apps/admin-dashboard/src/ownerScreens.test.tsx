import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { RID, TEAM_CAPS, detailRoutes, member, mount, setup } from "./testkit";

setup();

const ADMIN = `/api/admin/restaurants/${RID}`;
const PATH = `/restaurants/${RID}`;
const waiting = {
  item_id: "00000000-0000-0000-0000-000000000021",
  name: "Masala Dosa",
  revision_id: "00000000-0000-0000-0000-000000000041",
  content_sha256: "a".repeat(64),
  dietary_class: "veg",
  jain_friendly: false,
  vegan: false,
  allergen_state: "not_provided",
  allergen_codes: [],
};

describe("role switches and confirmations in the admin", () => {
  it("only the Platform Owner sees the switches", async () => {
    mount(TEAM_CAPS, detailRoutes(), PATH);
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByRole("heading", { name: "What Managers and Staff may do" })).toBeNull();
  });

  it("shows the switches with the internal capability", async () => {
    mount(
      [...TEAM_CAPS, "restaurants.role_switches.manage"],
      {
        ...detailRoutes(),
        [`GET ${ADMIN}/role-switches`]: {
          body: {
            switches: [{ key: "staff.prices", role: "staff", is_on: true, available: true }],
          },
        },
      },
      PATH,
    );
    expect(await screen.findByRole("switch", { name: "Staff may change prices" })).toBeDefined();
  });

  it("a confirmation given by phone or WhatsApp can be recorded", async () => {
    const owner = member("00000000-0000-0000-0000-0000000000e3", "Test Owner", "owner", "active");
    const seen = mount(
      [...TEAM_CAPS, "restaurants.dietary_attributes.set"],
      {
        ...detailRoutes({}, [owner]),
        [`GET ${ADMIN}/dietary-confirmations`]: { body: { waiting: [waiting] } },
        [`POST ${ADMIN}/dietary-confirmations`]: { status: 204 },
      },
      PATH,
    );
    await screen.findByRole("option", { name: "Test Owner" });
    fireEvent.change(screen.getByLabelText("Who confirmed"), {
      target: { value: owner.user_id },
    });
    fireEvent.change(screen.getByLabelText("How"), { target: { value: "whatsapp" } });
    fireEvent.change(screen.getByLabelText("When they confirmed (India time)"), {
      target: { value: "2026-12-23T10:00" },
    });
    fireEvent.click(screen.getByRole("button", { name: "These are right: Masala Dosa" }));
    await waitFor(() => expect(seen.some((s) => s.method === "POST")).toBe(true));
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      versions: [{ revision_id: waiting.revision_id, content_sha256: waiting.content_sha256 }],
      confirmed_by: owner.user_id,
      confirmed_via: "whatsapp",
      confirmed_at: "2026-12-23T04:30:00Z",
    });
  });
});
