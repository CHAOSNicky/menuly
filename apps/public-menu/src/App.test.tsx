import type { components } from "@menuly/api-client";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import indexHtml from "../index.html?raw";
import { App } from "./App";
import { strings } from "./strings";

const photo = { name: "b".repeat(32), widths: [320], width: 320, height: 240 };

const dish = (id: string, name: string, highlight: "bestseller" | null) => ({
  id,
  names: { en: name },
  descriptions: null,
  portions: null,
  ingredients: [],
  photo,
  available: true,
  dietary_class: "veg" as const,
  jain_friendly: false,
  vegan: false,
  allergen_state: "not_provided" as const,
  allergen_codes: [],
  prices: [{ id: `${id}-price`, label: null, amount_paise: 9000, offer_paise: null }],
  cook_minutes: null,
  spice_level: null,
  serves_min: null,
  serves_max: null,
  calories_kcal: null,
  highlight,
  pairs_with: [],
});

const menu: components["schemas"]["PublicMenu"] = {
  state: "live",
  template: "ember",
  main_colour: "",
  accent_colour: "",
  effects: false,
  logo: { ...photo, name: "a".repeat(32) },
  cover: null,
  google_rating: "",
  google_reviews: 0,
  name: { en: "Idli House" },
  slogan: null,
  description: null,
  languages: ["en", "kn"],
  locality: null,
  city: null,
  tax_display: "inclusive",
  categories: [
    {
      id: "c1",
      names: { en: "Tiffin" },
      dishes: [
        dish("d1", "Masala Dosa", "bestseller"),
        dish("d2", "Vada", "bestseller"),
        dish("d3", "Idli", null),
      ],
    },
  ],
  price_labels: {},
  words: { dietary: { veg: { en: "Veg" } }, dietary_attribute: {}, allergen: {} },
};

const fetchMock = vi.fn<typeof fetch>();
const answer = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status }));

const at = (path: string) => window.history.pushState({}, "", path);

// The menu as the server writes it into the page, before the app has arrived.
function plainPage() {
  const plain = document.createElement("div");
  plain.id = "plain";
  const main = document.createElement("main");
  main.className = "plain";
  const title = document.createElement("h1");
  title.textContent = "Idli House";
  main.append(title);
  plain.append(main);
  document.body.append(plain);
}
const hasPlain = () => document.getElementById("plain") !== null;

// The answer in the language that was asked for.
const answerIn = (url: string) => {
  const locale = new URL(url, "https://alpha.menuly.co.in").searchParams.get("locale");
  return answer(200, locale === "kn" ? { ...menu, name: { ...menu.name, kn: "ಇಡ್ಲಿ ಮನೆ" } } : menu);
};

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  at("/");
});
afterEach(() => {
  cleanup();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  document.getElementById("plain")?.remove();
  document.documentElement.lang = "en";
  Reflect.deleteProperty(navigator, "share");
  Reflect.deleteProperty(navigator, "clipboard");
});

describe("the public menu page", () => {
  it("draws a live menu in English and offers its languages", async () => {
    fetchMock.mockImplementation(() => answer(200, menu));
    render(<App />);
    expect(screen.getByRole("status").textContent).toBe(strings.en.loading);
    expect(await screen.findByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    expect(screen.getAllByRole("button", { name: "Masala Dosa" }).length).toBeGreaterThan(0);
    const languages = screen.getByRole("group", { name: "Language" });
    expect(
      within(languages)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["English", "ಕನ್ನಡ"]);
    expect(document.title).toBe("Idli House");
    expect(fetchMock.mock.calls[0]?.[0]).toBe(`/api/public/menus/${window.location.hostname}`);
  });

  it("uses WebP with JPEG as fallback and loads only the first pictures at once", async () => {
    fetchMock.mockImplementation(() => answer(200, menu));
    const { container } = render(<App />);
    await screen.findByRole("heading", { level: 1, name: "Idli House" });
    const pictures = [...container.querySelectorAll("picture")];
    for (const picture of pictures) {
      expect(picture.querySelector("source")?.type).toBe("image/webp");
      expect(picture.querySelector("source")?.srcset).toContain(".webp 320w");
      expect(picture.querySelector("img")?.getAttribute("src")).toMatch(/^\/media\/.+-320\.jpg$/);
      // Its drawn width is named, so that a phone takes the small file.
      expect(picture.querySelector("source")?.getAttribute("sizes")).toMatch(/px|vw/);
      expect(picture.querySelector("img")?.getAttribute("sizes")).toMatch(/px|vw/);
    }
    // The logo and the first slide; every other picture waits until it is near.
    const eager = pictures.filter((p) => p.querySelector("img")?.getAttribute("loading") === null);
    expect(eager).toHaveLength(2);
    expect(pictures.length).toBeGreaterThan(4);
  });

  it("says that a paused menu is not available, with the restaurant's name", async () => {
    fetchMock.mockImplementation(() => answer(200, { state: "paused", name: menu.name }));
    render(<App />);
    expect(await screen.findByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    expect(screen.getByText(strings.en.paused)).toBeDefined();
    expect(screen.getByText(strings.en.askStaff)).toBeDefined();
    expect(screen.queryByRole("button", { name: strings.en.share })).toBeNull();
  });

  it("says that there is no menu at an address without one", async () => {
    fetchMock.mockImplementation(() => answer(404, { code: "not_found" }));
    render(<App />);
    expect(
      await screen.findByRole("heading", { level: 1, name: strings.en.notFound }),
    ).toBeDefined();
  });

  it("says the same for a path that is not the menu, without a read", () => {
    at("/somewhere");
    render(<App />);
    expect(screen.getByRole("heading", { level: 1, name: strings.en.notFound })).toBeDefined();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each([
    ["an error answer", () => answer(500, { code: "internal" })],
    ["too many reads from one address", () => answer(429, { code: "throttled" })],
    ["no answer", () => Promise.reject(new TypeError("offline"))],
  ])("offers to try again after %s", async (_, failure) => {
    fetchMock.mockImplementationOnce(failure).mockImplementation(() => answer(200, menu));
    render(<App />);
    expect(await screen.findByRole("heading", { level: 1, name: strings.en.failed })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: strings.en.tryAgain }));
    expect(await screen.findByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
  });

  it("is kept out of search engines", () => {
    expect(indexHtml).toMatch(/<meta name="robots" content="noindex" \/>/);
  });

  it("has every text in the four languages", () => {
    for (const locale of ["kn", "hi", "ta"] as const) {
      expect(Object.keys(strings[locale]).sort()).toEqual(Object.keys(strings.en).sort());
      for (const [key, text] of Object.entries(strings[locale])) {
        expect(text, `${locale}.${key}`).not.toBe(strings.en[key as keyof typeof strings.en]);
      }
    }
  });
});

const heading = (name: string) => screen.findByRole("heading", { level: 1, name });
const kannada = () => screen.getByRole("button", { name: "ಕನ್ನಡ" });
const urls = () => fetchMock.mock.calls.map((c) => c[0]);

describe("the language", () => {
  it("is read, shown and written to the address when it is chosen", async () => {
    fetchMock.mockImplementation((url) => answerIn(url as string));
    render(<App />);
    await heading("Idli House");
    fireEvent.click(kannada());
    // The old menu stays until the answer is there.
    expect(screen.getByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    await heading("ಇಡ್ಲಿ ಮನೆ");
    expect(urls()[1]).toBe(`/api/public/menus/${window.location.hostname}?locale=kn`);
    expect(window.location.search).toBe("?lang=kn");
    expect(document.documentElement.lang).toBe("kn");
    expect(document.title).toBe("ಇಡ್ಲಿ ಮನೆ");
    expect(document.cookie).toBe("");
    expect(window.localStorage.length + window.sessionStorage.length).toBe(0);
  });

  it("is read once", async () => {
    fetchMock.mockImplementation((url) => answerIn(url as string));
    render(<App />);
    await heading("Idli House");
    fireEvent.click(kannada());
    await heading("ಇಡ್ಲಿ ಮನೆ");
    fireEvent.click(screen.getByRole("button", { name: "English" }));
    await heading("Idli House");
    expect(window.location.search).toBe("");
    fireEvent.click(kannada());
    await heading("ಇಡ್ಲಿ ಮನೆ");
    expect(urls()).toHaveLength(2);
  });

  it("is that of the address", async () => {
    at("/?lang=kn");
    fetchMock.mockImplementation((url) => answerIn(url as string));
    render(<App />);
    await heading("ಇಡ್ಲಿ ಮನೆ");
    expect(urls()).toEqual([`/api/public/menus/${window.location.hostname}?locale=kn`]);
  });

  it("is English when the menu does not have the one of the address", async () => {
    at("/?lang=ta");
    fetchMock.mockImplementation((url) => answerIn(url as string));
    render(<App />);
    await heading("Idli House");
    await waitFor(() => expect(window.location.search).toBe(""));
    expect(screen.getByRole("group", { name: "Language" })).toBeDefined();
  });

  it("stays the old one, and says so, when the read fails", async () => {
    fetchMock.mockImplementationOnce((url) => answerIn(url as string));
    fetchMock.mockImplementationOnce(() => Promise.reject(new TypeError("offline")));
    fetchMock.mockImplementation((url) => answerIn(url as string));
    render(<App />);
    await heading("Idli House");
    fireEvent.click(kannada());
    expect((await screen.findByRole("alert")).textContent).toBe(strings.en.languageFailed);
    expect(screen.getByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    expect(window.location.search).toBe("");
    fireEvent.click(kannada());
    await heading("ಇಡ್ಲಿ ಮನೆ");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says on the paused page too that the read failed", async () => {
    fetchMock.mockImplementationOnce(() => answer(200, { state: "paused", name: menu.name }));
    fetchMock.mockImplementationOnce(() => Promise.reject(new TypeError("offline")));
    render(<App />);
    await heading("Idli House");
    fireEvent.click(kannada());
    expect((await screen.findByRole("alert")).textContent).toBe(strings.en.languageFailed);
    expect(screen.getByText(strings.en.paused)).toBeDefined();
  });

  it("is the one chosen last", async () => {
    let arrive: (answer: Response) => void = () => {};
    fetchMock.mockImplementationOnce((url) => answerIn(url as string));
    fetchMock.mockImplementationOnce(() => new Promise<Response>((done) => (arrive = done)));
    render(<App />);
    await heading("Idli House");
    fireEvent.click(kannada());
    fireEvent.click(screen.getByRole("button", { name: "English" }));
    await act(async () => arrive(await answerIn("/?locale=kn")));
    expect(screen.getByRole("heading", { level: 1, name: "Idli House" })).toBeDefined();
    expect(window.location.search).toBe("");
  });
});

describe("the menu the server wrote", () => {
  it("leaves once the design is drawn", async () => {
    plainPage();
    fetchMock.mockImplementation(() => answer(200, menu));
    render(<App />);
    await screen.findByRole("group", { name: "Language" });
    await waitFor(() => expect(hasPlain()).toBe(false));
  });

  it.each([
    ["the design", () => answer(200, menu)],
    ["the paused page", () => answer(200, { state: "paused", name: menu.name })],
    ["the not-found page", () => answer(404, { code: "not_found" })],
  ])("is never on the screen beside %s", async (name, reply) => {
    at(`/?page=${name.replace(/ /g, "-")}`);
    plainPage();
    fetchMock.mockImplementation(reply);
    const container = document.body.appendChild(document.createElement("div"));
    let together = false;
    const watch = new MutationObserver(() => {
      if (hasPlain() && container.querySelector("h1")) together = true;
    });
    watch.observe(document.body, { childList: true, subtree: true });
    render(<App />, { container });
    await waitFor(() => expect(hasPlain()).toBe(false));
    watch.disconnect();
    container.remove();
    expect(together).toBe(false);
  });

  it("is kept when the answer does not come, with Try again", async () => {
    plainPage();
    fetchMock.mockImplementationOnce(() => Promise.reject(new TypeError("offline")));
    fetchMock.mockImplementation(() => answer(200, menu));
    render(<App />);
    expect((await screen.findByRole("alert")).textContent).toContain(strings.en.fullFailed);
    expect(hasPlain()).toBe(true);
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: strings.en.tryAgain }));
    await screen.findByRole("group", { name: "Language" });
    await waitFor(() => expect(hasPlain()).toBe(false));
  });

  it.each([
    ["paused", () => answer(200, { state: "paused", name: menu.name })],
    ["not there", () => answer(404, { code: "not_found" })],
  ])("gives way to the page that says the menu is %s", async (_, reply) => {
    plainPage();
    fetchMock.mockImplementation(reply);
    render(<App />);
    await waitFor(() => expect(hasPlain()).toBe(false));
  });
});

describe("a dish page on the diner's phone", () => {
  const open = async () => {
    vi.spyOn(window, "scrollTo").mockImplementation(() => {});
    fetchMock.mockImplementation(() =>
      answer(200, {
        ...menu,
        categories: [
          {
            ...menu.categories[0],
            dishes: [
              { ...dish("d1", "Masala Dosa", null), pairs_with: ["d2"] },
              dish("d2", "Vada", null),
            ],
          },
        ],
      }),
    );
    render(<App />);
    await heading("Idli House");
    const opener = screen.getAllByRole("button", { name: "Masala Dosa" })[0] as HTMLElement;
    opener.focus();
    fireEvent.click(opener);
    await heading("Masala Dosa");
    return opener;
  };

  it("is left by the phone's Back, with the place kept", async () => {
    const opener = await open();
    act(() => window.history.back());
    await heading("Idli House");
    expect(document.activeElement).toBe(opener);
  });

  it("is left by Back to menu and by Escape, and takes its step with it", async () => {
    const opener = await open();
    fireEvent.click(screen.getByRole("button", { name: "Back to menu" }));
    await heading("Idli House");
    expect(window.history.state).not.toHaveProperty("mrDish");
    fireEvent.click(opener);
    fireEvent.keyDown(await heading("Masala Dosa"), { key: "Escape" });
    await heading("Idli House");
    expect(window.history.state).not.toHaveProperty("mrDish");
  });

  it("needs one Back after a paired dish", async () => {
    await open();
    const steps = window.history.length;
    fireEvent.click(screen.getByRole("button", { name: "Vada" }));
    await heading("Vada");
    expect(window.history.length).toBe(steps);
    act(() => window.history.back());
    await heading("Idli House");
  });

  it("needs one Back after the phone's Forward onto an old dish", async () => {
    const opener = await open();
    act(() => window.history.back());
    await heading("Idli House");
    // Forward lands on the old dish step, and the page goes back from it.
    const steps: boolean[] = [];
    const note = () => steps.push("mrDish" in (window.history.state as object));
    window.addEventListener("popstate", note);
    act(() => window.history.forward());
    await waitFor(() => expect(steps).toEqual([true, false]));
    window.removeEventListener("popstate", note);
    fireEvent.click(opener);
    await heading("Masala Dosa");
    act(() => window.history.back());
    await heading("Idli House");
  });

  it("shows the list after a reload", async () => {
    window.history.pushState({ mrDish: true }, "", "/");
    fetchMock.mockImplementation(() => answer(200, menu));
    render(<App />);
    await heading("Idli House");
    await waitFor(() => expect(window.history.state).not.toEqual({ mrDish: true }));
  });
});

describe("sharing and the foot of the page", () => {
  const draw = async () => {
    fetchMock.mockImplementation(() => answer(200, menu));
    render(<App />);
    await heading("Idli House");
    return screen.getByRole("button", { name: strings.en.share });
  };

  it("uses the phone's share sheet with the plain address", async () => {
    at("/?lang=en");
    const share = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "share", { value: share, configurable: true });
    fireEvent.click(await draw());
    expect(share).toHaveBeenCalledWith({
      title: "Idli House",
      url: `${window.location.origin}/`,
    });
  });

  it("says nothing when the diner closes the share sheet", async () => {
    const share = vi.fn(() => Promise.reject(new DOMException("closed", "AbortError")));
    const copy = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "share", { value: share, configurable: true });
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: copy },
      configurable: true,
    });
    const button = await draw();
    await act(async () => fireEvent.click(button));
    expect(copy).not.toHaveBeenCalled();
    expect(screen.queryByText(strings.en.copied)).toBeNull();
  });

  it("copies the address where there is no share sheet", async () => {
    const copy = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: copy },
      configurable: true,
    });
    fireEvent.click(await draw());
    expect(await screen.findByText(strings.en.copied)).toBeDefined();
    expect(copy).toHaveBeenCalledWith(`${window.location.origin}/`);
  });

  it("links the privacy notice in the diner's language and the main site", async () => {
    await draw();
    const site = `${window.location.protocol}//${window.location.host}`;
    expect(screen.getByRole("link", { name: "Privacy" }).getAttribute("href")).toBe(
      `${site}/privacy/#en`,
    );
    expect(screen.getByRole("link", { name: "Powered by Menuly" }).getAttribute("href")).toBe(
      `${site}/`,
    );
    expect(screen.getByText("Diet and allergen details come from the restaurant.")).toBeDefined();
  });

  it("says that there are no dishes when the menu has none to show", async () => {
    fetchMock.mockImplementation(() => answer(200, { ...menu, categories: [] }));
    render(<App />);
    await heading("Idli House");
    expect(
      screen.getByText("There are no dishes to show right now. Please ask the staff."),
    ).toBeDefined();
    expect(screen.queryByText("No dishes match your search.")).toBeNull();
  });
});

describe("the pages without a menu", () => {
  it.each([
    ["paused", () => answer(200, { state: "paused", name: menu.name }), strings.kn.paused],
    ["not found", () => answer(404, { code: "not_found" }), strings.kn.notFound],
  ])("offer the four languages when the menu is %s", async (state, reply, words) => {
    at(`/?page=${state.replace(" ", "-")}`);
    fetchMock.mockImplementation(reply);
    render(<App />);
    fireEvent.click(await screen.findByRole("button", { name: "ಕನ್ನಡ" }));
    expect(await screen.findByText(words)).toBeDefined();
    expect(screen.getAllByRole("button")).toHaveLength(4);
    expect(document.documentElement.lang).toBe("kn");
  });
});
