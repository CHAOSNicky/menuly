import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { fixture } from "./fixture";
import { Menu } from "./Menu";

afterEach(() => cleanup());

describe("menu", () => {
  // First in this file: a design that has arrived draws at once.
  it("shows the page's own words until the design has arrived", async () => {
    render(<Menu view={fixture} locale="en" onLocale={() => {}} loading={<p>Wait</p>} />);
    expect(screen.getByText("Wait")).toBeTruthy();
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByText("Wait")).toBeNull();
  });

  it.each(["ember", "blossom"] as const)(
    "draws the %s design with its colours",
    async (template) => {
      const { container } = render(
        <Menu view={{ ...fixture, template }} locale="kn" onLocale={() => {}} />,
      );
      const heading = await screen.findByRole("heading", { level: 1, name: "ಇಟುಇ ಕೆಫೆ" });
      expect(heading.closest(`.mr-${template}`)).not.toBeNull();
      const root = container.firstElementChild as HTMLElement;
      expect(root.getAttribute("lang")).toBe("kn");
      expect(root.style.getPropertyValue("--mr-button")).toMatch(/^#/);
    },
  );
});
