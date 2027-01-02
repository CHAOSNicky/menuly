import { cleanup, configure, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { en } from "@menuly/i18n/en";
import { adminBase, base, mount, rid } from "./fixtures";
import { QrCode } from "./QrCode";

configure({ asyncUtilTimeout: 4000 });
beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const link = "https://menuly.co.in/q/abcdefghjkmn";
const url = { body: { url: link } };
const menuUrl = "https://e2e-cafe.menuly.co.in";

describe("the restaurant's QR code", () => {
  it("shows the code with a text alternative, its address and both downloads", async () => {
    mount(<QrCode api="restaurant" rid={rid} live menuUrl={menuUrl} />, {
      [`GET ${base}/qr`]: url,
    });
    const image = await screen.findByRole("img", { name: en["qr.alt"] });
    expect(image.getAttribute("src")).toBe(`${base}/qr/image?format=svg`);
    expect(screen.getByText(link)).toBeTruthy();
    for (const [name, format] of [
      [en["qr.download_png"], "png"],
      [en["qr.download_svg"], "svg"],
    ] as const) {
      const download = screen.getByRole("link", { name });
      expect(download.getAttribute("href")).toBe(`${base}/qr/image?format=${format}&download=1`);
      expect(download.hasAttribute("download")).toBe(true);
    }
    expect(screen.getByRole("link", { name: en["qr.open"] }).getAttribute("href")).toBe(menuUrl);
    expect(screen.queryByText(en["qr.not_live"])).toBeNull();
    expect(screen.queryByRole("link", { name: en["qr.tables_link"] })).toBeNull();
  });

  it("says that diners see no menu yet before it is live", async () => {
    mount(<QrCode api="restaurant" rid={rid} live={false} menuUrl={menuUrl} />, {
      [`GET ${base}/qr`]: url,
    });
    expect(await screen.findByText(en["qr.not_live"])).toBeTruthy();
    expect(screen.queryByRole("link", { name: en["qr.open"] })).toBeNull();
  });

  it("points to the tables' codes for a person who manages tables", async () => {
    mount(<QrCode api="restaurant" rid={rid} live menuUrl={menuUrl} tablesPath="/tables" />, {
      [`GET ${base}/qr`]: url,
    });
    const tables = await screen.findByRole("link", { name: en["qr.tables_link"] });
    expect(tables.getAttribute("href")).toBe("/tables");
  });

  it("reads through the admin routes for the team", async () => {
    mount(
      <QrCode api="admin" rid={rid} live menuUrl={menuUrl} />,
      { [`GET ${adminBase}/qr`]: url },
      { internal: ["restaurants.access_all"] },
    );
    const image = await screen.findByRole("img", { name: en["qr.alt"] });
    expect(image.getAttribute("src")).toBe(`${adminBase}/qr/image?format=svg`);
  });

  it("offers to try again when the code cannot be read", async () => {
    let calls = 0;
    mount(<QrCode api="restaurant" rid={rid} live menuUrl={menuUrl} />, {
      [`GET ${base}/qr`]: () => (++calls === 1 ? problem(500, "internal") : url),
    });
    expect(await screen.findByText(en["qr.load_failed"])).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["common.retry"] }));
    expect(await screen.findByRole("img", { name: en["qr.alt"] })).toBeTruthy();
  });
});
