// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { en } from "./en";
import {
  isUILocale,
  LocaleProvider,
  LocaleScope,
  OWN_NAMES,
  UI_LOCALES,
  useLocale,
  useT,
} from "./index";
import type { UILocale } from "./index";

type Dictionary = Record<keyof typeof en, string>;

afterEach(cleanup);

describe("i18n", () => {
  it("missing Kannada key fails typecheck", () => {
    // @ts-expect-error a dictionary without every English key does not type-check
    const incomplete: Dictionary = { "language.label": "x" };
    expect(Object.keys(incomplete)).toHaveLength(1);
  });

  it("useT interpolates", () => {
    function Probe() {
      const t = useT();
      return <p>{t("home.signed_in_as", { name: "Test User" })}</p>;
    }
    render(
      <LocaleProvider locale="en">
        <Probe />
      </LocaleProvider>,
    );
    expect(screen.getByText("Signed in as Test User")).toBeDefined();
  });

  it("setLocale changes html lang", () => {
    let set: (l: UILocale) => void = () => {};
    function Probe() {
      const t = useT();
      set = useLocale().setLocale;
      return <p>{t("language.name.kn")}</p>;
    }
    render(
      <LocaleProvider locale="en">
        <Probe />
      </LocaleProvider>,
    );
    expect(document.documentElement.lang).toBe("en");
    expect(screen.getByText("Kannada")).toBeDefined();
    act(() => set("kn"));
    expect(document.documentElement.lang).toBe("kn");
    expect(screen.getByText("ಕನ್ನಡ")).toBeDefined();
  });

  function Probe() {
    const t = useT();
    return <p>{t("auth.login.title")}</p>;
  }

  it.each([
    ["hi", "लॉग इन"],
    ["ta", "உள்நுழைவு"],
  ] as const)("useT shows %s", (locale, title) => {
    render(
      <LocaleProvider locale={locale}>
        <Probe />
      </LocaleProvider>,
    );
    expect(screen.getByText(title)).toBeDefined();
    expect(document.documentElement.lang).toBe(locale);
  });

  it("an unknown language shows English", () => {
    render(
      <LocaleProvider locale={"fr" as UILocale}>
        <Probe />
      </LocaleProvider>,
    );
    expect(screen.getByText("Log in")).toBeDefined();
    expect(document.documentElement.lang).toBe("en");
  });

  it("knows the four languages and each name in its own script", () => {
    expect(UI_LOCALES).toEqual(["en", "kn", "hi", "ta"]);
    expect(UI_LOCALES.map((l) => OWN_NAMES[l])).toEqual(["English", "ಕನ್ನಡ", "हिन्दी", "தமிழ்"]);
    expect(isUILocale("ta")).toBe(true);
    expect([isUILocale("fr"), isUILocale(null), isUILocale(undefined)]).toEqual([
      false,
      false,
      false,
    ]);
  });
});

describe("LocaleScope", () => {
  it("leaves the document's language alone", () => {
    function Probe() {
      const t = useT();
      return <p>{t("language.name.kn")}</p>;
    }
    render(
      <LocaleProvider locale="en">
        <Probe />
        <LocaleScope locale="kn">
          <Probe />
        </LocaleScope>
      </LocaleProvider>,
    );
    const [outside, inside] = screen.getAllByText(/./, { selector: "p" });
    expect(inside?.textContent).not.toBe(outside?.textContent);
    expect(inside?.closest("div[lang]")?.getAttribute("lang")).toBe("kn");
    expect(document.documentElement.lang).toBe("en");
  });
});

describe("the kitchen's words", () => {
  it.each(UI_LOCALES)("does not call Undo what %s calls Cancel", (locale) => {
    function Probe() {
      const t = useT();
      return <p>{String(t("kitchen.undo") === t("actions.cancel"))}</p>;
    }
    const { container } = render(
      <LocaleProvider locale={locale}>
        <Probe />
      </LocaleProvider>,
    );
    expect(container.textContent).toBe("false");
  });
});
