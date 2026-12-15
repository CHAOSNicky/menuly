// @vitest-environment jsdom
import { act, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { en } from "./en";
import { LocaleProvider, useLocale, useT } from "./index";
import type { UILocale } from "./index";

type Dictionary = Record<keyof typeof en, string>;

describe("i18n", () => {
  it("missing Kannada key fails typecheck", () => {
    // @ts-expect-error a dictionary without every English key does not type-check
    const incomplete: Dictionary = { "language.label": "x" };
    expect(Object.keys(incomplete)).toHaveLength(1);
  });

  it("useT interpolates", () => {
    function Probe() {
      const t = useT();
      return <p>{t("language.switch_to", { language: "Kannada" })}</p>;
    }
    render(
      <LocaleProvider locale="en">
        <Probe />
      </LocaleProvider>,
    );
    expect(screen.getByText("Switch language to Kannada")).toBeDefined();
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
});
