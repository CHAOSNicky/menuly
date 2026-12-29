import { act, cleanup, configure, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { base, menu, mount, rid, standing } from "./fixtures";
import { PublishScreen } from "./PublishScreen";

// The menu is drawn when the test says so.
let draw: (() => void) | undefined;
vi.mock("@menuly/branding", () => ({
  brandingBase: () => "",
  ShownMenu: ({ onDrawn }: { onDrawn?: () => void }) => {
    draw = onDrawn;
    return <p>preview</p>;
  },
}));

configure({ asyncUtilTimeout: 4000 });
afterEach(() => cleanup());

describe("publish", () => {
  it("waits until the menu is drawn, not only read", async () => {
    mount(
      <PublishScreen rid={rid} publicUrl="https://x.example.test/" approvePath="/approve" />,
      {
        [`GET ${base}/publications/current`]: standing(),
        [`GET ${base}/publications/preview`]: { body: { menu_sha256: "a".repeat(64), menu } },
      },
      { caps: ["content.approve"] },
    );
    await screen.findByText("preview");
    const button = screen.getByRole("button", { name: "Publish" }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    act(() => draw?.());
    await waitFor(() => expect(button.disabled).toBe(false));
  });
});
