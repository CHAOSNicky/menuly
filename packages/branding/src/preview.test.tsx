import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import { membership, sessionOf } from "@menuly/dashboard-shell/testing";
import { en } from "@menuly/i18n/en";
import { base, previewBody, rid } from "./fixtures";
import { PreviewScreen } from "./PreviewScreen";

afterEach(cleanup);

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
