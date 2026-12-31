import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { dish, fixture, picture } from "./fixture";
import { DietMark } from "./parts/DietMark";
import { Facts } from "./parts/Facts";
import { LanguagePicker } from "./parts/LanguagePicker";
import { HoldPictures, Picture } from "./parts/Picture";
import { Placeholder } from "./parts/Placeholder";
import { Price } from "./parts/Price";
import { Search } from "./parts/Search";
import { Slides } from "./parts/Slides";
import { Spice } from "./parts/Spice";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("price", () => {
  it("reads an offer as the two prices", () => {
    const { container } = render(
      <Price price={{ id: "p", paise: 29900, offerPaise: 24900 }} locale="en" />,
    );
    expect(screen.getByText("Offer price ₹249, usual price ₹299")).toBeDefined();
    const seen = container.querySelector("[aria-hidden='true']");
    expect(seen?.textContent).toBe("₹249₹299");
  });

  it("shows the label, and paise only where there are some", () => {
    render(<Price price={{ id: "p", paise: 12050, label: { en: "Half" } }} locale="kn" />);
    expect(screen.getByText("Half").getAttribute("lang")).toBe("en");
    expect(screen.getByText("₹120.50")).toBeDefined();
  });
});

describe("marks", () => {
  it("the diet mark has a text", () => {
    render(<DietMark diet="veg" words={fixture.words} locale="kn" />);
    expect(screen.getByText("Veg").getAttribute("lang")).toBe("en");
  });

  it("an unconfirmed diet has no mark", () => {
    const { container } = render(<DietMark diet={null} words={fixture.words} locale="en" />);
    expect(container.childNodes).toHaveLength(0);
  });

  it("spice says its level", () => {
    render(<Spice level={3} locale="en" />);
    expect(screen.getByText("Spice: Medium-hot")).toBeDefined();
  });
});

describe("facts", () => {
  it("a dish without facts has no list, and no star", () => {
    const { container } = render(<Facts dish={dish("a", "A")} locale="en" />);
    expect(container.childNodes).toHaveLength(0);
  });

  it("shows time, people and calories", () => {
    render(
      <Facts dish={dish("a", "A", { cookMinutes: 15, serves: [2, 3], kcal: 420 })} locale="en" />,
    );
    expect(screen.getByText("Cooking time (min): 15")).toBeDefined();
    expect(screen.getByText("Serves: 2–3")).toBeDefined();
    expect(screen.getByText("Calories (kcal): 420")).toBeDefined();
    expect(screen.queryByText(/Rated/)).toBeNull();
  });

  it("one end of serves is one number", () => {
    render(<Facts dish={dish("a", "A", { serves: [1, 1] })} locale="en" />);
    expect(screen.getByText("Serves: 1")).toBeDefined();
  });

  it("shows the diners' rating only when there is one", () => {
    render(<Facts dish={dish("a", "A", { rating: { average: 4.25, count: 12 } })} locale="en" />);
    expect(screen.getByText("Rated 4.3 out of 5 by diners. Ratings: 12")).toBeDefined();
  });
});

describe("picture", () => {
  it("offers WebP where there is one and loads late", () => {
    const { container } = render(
      <Picture picture={{ ...picture(), webpSrcSet: "a.webp 320w" }} alt="Dosa" />,
    );
    expect(container.querySelector("source")?.getAttribute("type")).toBe("image/webp");
    expect(screen.getByRole("img", { name: "Dosa" }).getAttribute("loading")).toBe("lazy");
  });

  it("an eager picture is not held back", () => {
    render(<Picture picture={picture()} alt="Dosa" eager />);
    expect(screen.getByRole("img").getAttribute("loading")).toBeNull();
  });

  it("the placeholder is a drawing that screen readers skip", () => {
    const { container } = render(<Placeholder />);
    expect(container.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
    expect(screen.queryByRole("img")).toBeNull();
  });
});

const slides = ["one", "two", "three"].map((id) => ({ id, content: <p>{id}</p> }));
const current = () =>
  screen
    .getAllByRole("button", { name: /^Slide: / })
    .find((b) => b.getAttribute("aria-current") === "true")
    ?.getAttribute("aria-label");
const tick = () => act(() => vi.advanceTimersByTime(4500));

describe("slides", () => {
  it("move by themselves until paused", () => {
    vi.useFakeTimers();
    render(<Slides slides={slides} label="Offers" effects locale="en" />);
    expect(current()).toBe("Slide: 1");
    tick();
    expect(current()).toBe("Slide: 2");
    fireEvent.click(screen.getByRole("button", { name: "Pause slides" }));
    tick();
    tick();
    expect(current()).toBe("Slide: 2");
    fireEvent.click(screen.getByRole("button", { name: "Play slides" }));
    tick();
    expect(current()).toBe("Slide: 3");
  });

  it("stop at the first touch or focus", () => {
    vi.useFakeTimers();
    render(<Slides slides={slides} label="Offers" effects locale="en" />);
    fireEvent.pointerDown(screen.getByText("one"));
    tick();
    expect(current()).toBe("Slide: 1");
  });

  it.each([
    ["effects are off", false, false],
    ["the phone asks for less motion", true, true],
  ])("do not move when %s", (_name, effects, reduced) => {
    vi.useFakeTimers();
    vi.stubGlobal("matchMedia", () => ({
      matches: reduced,
      addEventListener: () => {},
      removeEventListener: () => {},
    }));
    render(<Slides slides={slides} label="Offers" effects={effects} locale="en" />);
    expect(vi.getTimerCount()).toBe(0);
    expect(screen.queryByRole("button", { name: /slides$/ })).toBeNull();
  });

  it("go where a button sends them, past the scroll events on the way", () => {
    render(<Slides slides={slides} label="Offers" effects locale="en" />);
    const track = screen.getByText("one").parentElement?.parentElement as HTMLElement;
    Object.defineProperty(track, "clientWidth", { value: 300 });
    const sent = vi.fn();
    track.scrollTo = sent;
    const at = (left: number) => {
      track.scrollLeft = left;
      fireEvent.scroll(track);
    };
    fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(sent).toHaveBeenLastCalledWith({ left: 300, behavior: "smooth" });
    at(10);
    expect(current()).toBe("Slide: 2");
    at(300);
    expect(current()).toBe("Slide: 2");
    expect(sent).toHaveBeenCalledTimes(1);
    // A swipe after it moves the dots, and is not answered with a scroll.
    fireEvent.pointerDown(track);
    at(590);
    expect(current()).toBe("Slide: 3");
    expect(sent).toHaveBeenCalledTimes(1);
    // A wheel that takes over half way is followed too.
    fireEvent.click(screen.getByRole("button", { name: "Slide: 1" }));
    at(500);
    fireEvent.wheel(track);
    at(310);
    expect(current()).toBe("Slide: 2");
  });

  it("one slide has no controls", () => {
    render(<Slides slides={slides.slice(0, 1)} label="Offers" effects locale="en" />);
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("search and language", () => {
  it("reports what is typed and the veg choice", () => {
    const onQuery = vi.fn();
    const onVegOnly = vi.fn();
    render(<Search query="" onQuery={onQuery} vegOnly={false} onVegOnly={onVegOnly} locale="en" />);
    fireEvent.change(screen.getByRole("searchbox", { name: "Search dishes" }), {
      target: { value: "dosa" },
    });
    expect(onQuery).toHaveBeenCalledWith("dosa");
    const veg = screen.getByRole("button", { name: "Veg only" });
    expect(veg.getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(veg);
    expect(onVegOnly).toHaveBeenCalledWith(true);
  });

  it("shows each language in its own script and marks it", () => {
    const onLocale = vi.fn();
    render(<LanguagePicker languages={["en", "kn", "ta"]} locale="kn" onLocale={onLocale} />);
    const kannada = screen.getByRole("button", { name: "ಕನ್ನಡ" });
    expect(kannada.getAttribute("lang")).toBe("kn");
    expect(kannada.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "தமிழ்" }));
    expect(onLocale).toHaveBeenCalledWith("ta");
  });

  it("one language needs no picker", () => {
    const { container } = render(
      <LanguagePicker languages={["en"]} locale="en" onLocale={() => {}} />,
    );
    expect(container.childNodes).toHaveLength(0);
  });
});

describe("a picture that waits", () => {
  const view = {
    src: "/p.jpg",
    srcSet: "/p.jpg 320w",
    webpSrcSet: "/p.webp 320w",
    width: 320,
    height: 240,
  };

  // The browser's watch, which the test moves by hand.
  function watched() {
    let seen: (near: boolean) => void = () => {};
    const margins: (string | undefined)[] = [];
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        constructor(
          found: (entries: { isIntersecting: boolean }[]) => void,
          options: IntersectionObserverInit,
        ) {
          margins.push(options.rootMargin);
          seen = (near) => found([{ isIntersecting: near }]);
        }
        observe() {}
        disconnect() {}
      },
    );
    return { scroll: (near: boolean) => act(() => seen(near)), margins };
  }

  const held = (eager: boolean) =>
    render(
      <HoldPictures value>
        <Picture picture={view} alt="Dosa" eager={eager} />
      </HoldPictures>,
    );

  it("asks for nothing until it is near the screen", () => {
    const { scroll, margins } = watched();
    const { container } = held(false);
    const img = screen.getByRole("img", { name: "Dosa" });
    expect(img.getAttribute("src")).toBeNull();
    expect(img.getAttribute("srcset")).toBeNull();
    expect(container.querySelector("source")).toBeNull();
    scroll(false);
    expect(img.getAttribute("src")).toBeNull();
    scroll(true);
    expect(img.getAttribute("src")).toBe("/p.jpg");
    expect(container.querySelector("source")?.srcset).toBe("/p.webp 320w");
    expect(margins).toEqual(["100px 0px"]);
  });

  it("asks at once when it is eager", () => {
    watched();
    held(true);
    expect(screen.getByRole("img", { name: "Dosa" }).getAttribute("src")).toBe("/p.jpg");
  });

  it("is left to the browser outside the diner's page", () => {
    watched();
    render(<Picture picture={view} alt="Dosa" />);
    expect(screen.getByRole("img", { name: "Dosa" }).getAttribute("src")).toBe("/p.jpg");
  });
});
