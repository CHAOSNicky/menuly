import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { TEAM_CAPS, mount, setup } from "../testkit";

setup();

const CAPS = [...TEAM_CAPS, "platform.settings.manage"];
const LIST = "GET /api/admin/vocabulary";
const APPROVE = "POST /api/admin/vocabulary/kn/approve";

const label = (text: string, approved = false) => ({ text, approved });

function term(kind: string, code: string, english: string, kn: string, approved = false) {
  return {
    kind,
    code,
    english,
    labels: { kn: label(kn, approved), hi: label("दूध"), ta: label("பால்") },
  };
}

const TERMS = {
  body: {
    terms: [
      term("allergen", "milk", "Milk", "ಹಾಲು"),
      term("allergen", "fish", "Fish", "ಮೀನು"),
      term("dietary", "veg", "Vegetarian", "ಸಸ್ಯಾಹಾರ", true),
    ],
  },
};

const input = (name: string) => screen.getByRole("textbox", { name }) as HTMLInputElement;
const row = (english: string) => input(english).closest("li") as HTMLElement;

describe("vocabulary page", () => {
  it("lists drafts as not approved", async () => {
    mount(CAPS, { [LIST]: TERMS }, "/vocabulary");
    expect(await screen.findByRole("heading", { level: 1, name: "Public words" })).toBeDefined();
    await screen.findByRole("heading", { level: 2, name: "Allergens" });
    expect(input("Milk").value).toBe("ಹಾಲು");
    expect(input("Milk").getAttribute("lang")).toBe("kn");
    expect(within(row("Milk")).getByText("Not approved")).toBeDefined();
    expect(within(row("Vegetarian")).queryByText("Not approved")).toBeNull();
    expect(within(row("Vegetarian")).queryByRole("button", { name: /Approve/ })).toBeNull();
    expect(screen.getByRole("button", { name: "Approve all (2)" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Hindi" }));
    expect(input("Milk").value).toBe("दूध");
    expect(input("Milk").getAttribute("lang")).toBe("hi");
    expect(screen.getByRole("button", { name: "Approve all (3)" })).toBeDefined();
  });

  it("approve all sends every unapproved row with the label seen", async () => {
    const seen = mount(CAPS, { [LIST]: TERMS, [APPROVE]: { status: 204 } }, "/vocabulary");
    fireEvent.click(await screen.findByRole("button", { name: "Approve all (2)" }));
    await waitFor(() => expect(seen.some((r) => r.method === "POST")).toBe(true));
    expect(seen.find((r) => r.method === "POST")?.body).toEqual({
      labels: [
        { kind: "allergen", code: "milk", seen: "ಹಾಲು", label: "ಹಾಲು" },
        { kind: "allergen", code: "fish", seen: "ಮೀನು", label: "ಮೀನು" },
      ],
    });
    expect(await screen.findByText("Approved.")).toBeDefined();
    expect(
      seen.filter((r) => r.method === "GET" && r.path === "/api/admin/vocabulary").length,
    ).toBe(2);
  });

  it("an edited label is sent with its new text", async () => {
    const seen = mount(CAPS, { [LIST]: TERMS, [APPROVE]: { status: 204 } }, "/vocabulary");
    await screen.findByRole("heading", { level: 2, name: "Allergens" });
    fireEvent.change(input("Vegetarian"), { target: { value: "ಶಾಕಾಹಾರ" } });
    fireEvent.click(within(row("Vegetarian")).getByRole("button", { name: "Approve Vegetarian" }));
    await waitFor(() => expect(seen.some((r) => r.method === "POST")).toBe(true));
    expect(seen.find((r) => r.method === "POST")?.body).toEqual({
      labels: [{ kind: "dietary", code: "veg", seen: "ಸಸ್ಯಾಹಾರ", label: "ಶಾಕಾಹಾರ" }],
    });
  });

  it("a conflict reloads and keeps the typed text", async () => {
    let calls = 0;
    const seen = mount(
      CAPS,
      {
        [LIST]: () => {
          calls += 1;
          return calls === 1
            ? TERMS
            : { body: { terms: [term("allergen", "milk", "Milk", "ಹೊಸ ಹಾಲು")] } };
        },
        [APPROVE]: problem(409, "content_changed"),
      },
      "/vocabulary",
    );
    await screen.findByRole("heading", { level: 2, name: "Allergens" });
    fireEvent.change(input("Milk"), { target: { value: "ನನ್ನ ಹಾಲು" } });
    fireEvent.click(within(row("Milk")).getByRole("button", { name: "Approve Milk" }));
    expect((await screen.findByRole("alert")).textContent).toContain("changed");
    await waitFor(() => expect(screen.queryByRole("textbox", { name: "Fish" })).toBeNull());
    expect(input("Milk").value).toBe("ನನ್ನ ಹಾಲು");
    expect(within(row("Milk")).getByText("Saved now: ಹೊಸ ಹಾಲು")).toBeDefined();
    expect(seen.filter((r) => r.method === "POST").length).toBe(1);
  });

  it("shows a refused label beside its row", async () => {
    mount(
      CAPS,
      {
        [LIST]: TERMS,
        [APPROVE]: problem(422, "validation", { "labels[1].label": "wrong_script" }),
      },
      "/vocabulary",
    );
    fireEvent.click(await screen.findByRole("button", { name: "Approve all (2)" }));
    expect(
      await within(row("Fish")).findByText("Use this language's script or English letters."),
    ).toBeDefined();
    expect(input("Fish").getAttribute("aria-invalid")).toBe("true");
    cleanup();
  });

  it("navigation hidden without the capability", async () => {
    // Without restaurants.access_all the start page stays put.
    mount([], {}, "/");
    await screen.findByRole("heading", { level: 1, name: "Admin dashboard" });
    expect(screen.queryByRole("link", { name: "Public words" })).toBeNull();
    cleanup();
    mount(["platform.settings.manage"], {}, "/");
    expect(await screen.findByRole("link", { name: "Public words" })).toBeDefined();
  });
});
