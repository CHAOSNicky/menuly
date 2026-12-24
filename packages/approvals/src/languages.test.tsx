import type { UILocale } from "@menuly/i18n";
import { cleanup, configure, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { LanguagesScreen } from "./LanguagesScreen";
import { base, rid, session } from "./reviewFixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const LIST = `GET ${base}/languages`;

function language(locale: "kn" | "hi" | "ta", over: Record<string, unknown> = {}) {
  return {
    locale,
    enabled: true,
    total: 3,
    approved: 0,
    outdated: 0,
    waiting: 0,
    missing: 3,
    ...over,
  };
}

const languages = (kn: Record<string, unknown> = {}): Reply => ({
  body: { languages: [language("kn", kn), language("hi"), language("ta")] },
});

function mount(
  extra: Record<string, Reply>,
  sheetPath?: (locale: string) => string,
  locale: UILocale = "en",
) {
  const { client } = scripted({
    "GET /api/auth/session": session("restaurant", locale),
    ...extra,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <LanguagesScreen api="restaurant" rid={rid} sheetPath={sheetPath} />
    </AuthGate>,
    "/",
  );
}

const heading = (language: string) =>
  screen.getByRole("heading", { level: 2, name: new RegExp(language) });
const row = (language: string) => heading(language).closest("li") as HTMLElement;

describe("languages screen", () => {
  it("shows each language in its own script with its progress", async () => {
    mount({ [LIST]: languages({ approved: 1, outdated: 1, waiting: 0, missing: 1 }) });
    await screen.findByRole("heading", { level: 2, name: /Kannada/ });
    expect(within(row("Kannada")).getByText("ಕನ್ನಡ").getAttribute("lang")).toBe("kn");
    expect(within(row("Hindi")).getByText("हिन्दी").getAttribute("lang")).toBe("hi");
    expect(within(row("Tamil")).getByText("தமிழ்").getAttribute("lang")).toBe("ta");
    expect(within(row("Kannada")).getByText("1 of 3 approved")).toBeDefined();
    expect(within(row("Kannada")).getByText("1 to approve again")).toBeDefined();
    expect(within(row("Kannada")).getByText("1 not translated")).toBeDefined();
    expect(within(row("Kannada")).queryByText(/waiting/)).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("link", { name: /Open translations/ })).toBeNull();
  });

  it("shows a name once when the UI language is that language", async () => {
    mount({ [LIST]: languages() }, undefined, "kn");
    await screen.findByRole("heading", { level: 2, name: /ಕನ್ನಡ/ });
    expect(within(row("ಕನ್ನಡ")).getAllByText("ಕನ್ನಡ")).toHaveLength(1);
  });

  it("links to the sheet of each language", async () => {
    mount({ [LIST]: languages() }, (l) => `/sheet/${l}`);
    const link = await screen.findByRole("link", { name: "Open Kannada translations" });
    expect(link.getAttribute("href")).toBe("/sheet/kn");
  });
});

describe("picking languages", () => {
  it("languages are ticked, English is always on", async () => {
    const { client, seen } = scripted({
      "GET /api/auth/session": session("restaurant", "en"),
      [LIST]: languages(),
      [`PUT ${base}/languages`]: languages(),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <LanguagesScreen api="restaurant" rid={rid} mayPick />
      </AuthGate>,
      "/",
    );
    const english = (await screen.findByRole("checkbox", {
      name: "English (always on)",
    })) as HTMLInputElement;
    expect(english.checked && english.disabled).toBe(true);
    fireEvent.click(screen.getByRole("checkbox", { name: "Hindi" }));
    fireEvent.click(screen.getByRole("button", { name: "Save the languages" }));
    await screen.findByText("Saved.");
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({
      enabled: ["en", "kn", "ta"],
      from: ["en", "kn", "hi", "ta"],
    });
  });
});
