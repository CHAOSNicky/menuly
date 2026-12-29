import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import { membership, sessionOf } from "@menuly/dashboard-shell/testing";
import { en } from "@menuly/i18n/en";
import { base, previewBody, rid } from "./fixtures";
import { MenuPreview } from "./pages";
import { PreviewScreen } from "./PreviewScreen";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const widthOf = (wide: boolean) =>
  vi.stubGlobal("matchMedia", () => ({
    matches: wide,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));

function show() {
  const { client } = scripted({
    "GET /api/auth/session": sessionOf({
      kind: "restaurant",
      memberships: [membership(rid, "E2E Cafe", ["dashboard.view"])],
    }),
    [`GET ${base}/branding/preview`]: { body: previewBody() },
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <PreviewScreen rid={rid} api="restaurant" />
    </AuthGate>,
    "/",
  );
}

describe("PreviewScreen", () => {
  it("draws the saved menu, marked as a preview, in each of its languages", async () => {
    show();
    const region = await screen.findByRole("region", { name: en["branding.preview.title"] });
    expect(within(region).getByText(en["branding.preview.label"], { selector: "p" })).toBeTruthy();
    expect((await within(region).findByRole("heading", { level: 1 })).textContent).toContain(
      "E2E Cafe",
    );
    fireEvent.click(within(region).getByRole("button", { name: "ಕನ್ನಡ" }));
    expect((await within(region).findByRole("heading", { level: 1 })).textContent).toContain("ಕೆಫೆ");
  });

  it("fills the screen and closes again", async () => {
    show();
    fireEvent.click(await screen.findByRole("button", { name: en["branding.preview.full"] }));
    const close = screen.getByRole("button", { name: en["branding.preview.close"] });
    fireEvent.click(close);
    expect(screen.getByRole("button", { name: en["branding.preview.full"] })).toBeTruthy();
  });
});

describe("MenuPreview", () => {
  function beside(failed = 0) {
    const { client, seen } = scripted({
      "GET /api/auth/session": sessionOf({
        kind: "restaurant",
        memberships: [membership(rid, "E2E Cafe", ["dashboard.view"])],
      }),
      [`GET ${base}/branding/preview`]: () =>
        failed-- > 0 ? problem(500, "internal") : { body: previewBody() },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <p>the page</p>
        <MenuPreview rid={rid} api="restaurant" round={1} />
      </AuthGate>,
      "/",
    );
    return seen;
  }

  it("shows the phone beside a page on a wide screen", async () => {
    widthOf(true);
    beside();
    expect(await screen.findByRole("region", { name: en["branding.preview.title"] })).toBeTruthy();
  });

  it("says when the menu could not be read, and reads it again", async () => {
    widthOf(true);
    beside(1);
    expect(await screen.findByText(en["branding.preview.failed"])).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["common.retry"] }));
    expect(await screen.findByRole("region", { name: en["branding.preview.title"] })).toBeTruthy();
    expect(screen.queryByText(en["branding.preview.failed"])).toBeNull();
  });

  it("reads and draws nothing on a narrow screen", async () => {
    widthOf(false);
    const seen = beside();
    await screen.findByText("the page");
    expect(screen.queryByRole("region", { name: en["branding.preview.title"] })).toBeNull();
    expect(seen.some((s) => s.path.endsWith("/branding/preview"))).toBe(false);
  });
});
