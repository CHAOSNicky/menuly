import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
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
const PUT = `PUT ${base}/languages/kn/approver`;

function language(locale: "kn" | "hi" | "ta", over: Record<string, unknown> = {}) {
  return {
    locale,
    approver: "menuly_team",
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
  extra: Record<string, Reply | (() => Reply)>,
  props: { canSelect?: boolean; sheetPath?: (locale: string) => string } = {},
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": session("restaurant", "en"),
    ...extra,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <LanguagesScreen
        api="restaurant"
        rid={rid}
        canSelect={props.canSelect ?? true}
        sheetPath={props.sheetPath}
      />
    </AuthGate>,
    "/",
  );
  return seen;
}

const choice = (language: string) =>
  screen.getByRole("combobox", { name: `Who approves ${language}` }) as HTMLSelectElement;
const row = (language: string) => choice(language).closest("li") as HTMLElement;

describe("languages screen", () => {
  it("shows Menuly as the default", async () => {
    mount({
      [LIST]: languages({ approved: 1, outdated: 1, waiting: 0, missing: 1 }),
    });
    await screen.findByRole("combobox", { name: "Who approves Kannada" });
    expect(choice("Kannada").value).toBe("menuly_team");
    expect(within(row("Kannada")).getByText("ಕನ್ನಡ").getAttribute("lang")).toBe("kn");
    expect(within(row("Hindi")).getByText("हिन्दी").getAttribute("lang")).toBe("hi");
    expect(within(row("Tamil")).getByText("தமிழ்").getAttribute("lang")).toBe("ta");
    expect(within(row("Kannada")).getByText("1 of 3 approved")).toBeDefined();
    expect(within(row("Kannada")).getByText("1 to approve again")).toBeDefined();
    expect(within(row("Kannada")).getByText("1 not translated")).toBeDefined();
    expect(within(row("Kannada")).queryByText(/waiting/)).toBeNull();
    expect(screen.getByText(/later approvals/)).toBeDefined();
    expect(screen.queryByRole("link", { name: /Open translations/ })).toBeNull();
  });

  it("links to the sheet of each language", async () => {
    mount({ [LIST]: languages() }, { sheetPath: (l) => `/sheet/${l}` });
    const link = await screen.findByRole("link", { name: "Open Kannada translations" });
    expect(link.getAttribute("href")).toBe("/sheet/kn");
  });

  it("saves with the value it replaced", async () => {
    const seen = mount({
      [LIST]: languages(),
      [PUT]: { body: { locale: "kn", approver: "restaurant" } },
    });
    await screen.findByRole("combobox", { name: "Who approves Kannada" });
    fireEvent.change(choice("Kannada"), { target: { value: "restaurant" } });
    expect(await within(row("Kannada")).findByText("Saved.")).toBeDefined();
    expect(seen.find((r) => r.method === "PUT")?.body).toEqual({
      approver: "restaurant",
      from: "menuly_team",
    });
    expect(choice("Kannada").value).toBe("restaurant");
  });

  it("a conflict reloads the choice", async () => {
    let reads = 0;
    mount({
      [LIST]: () => {
        reads += 1;
        return languages(reads === 1 ? {} : { approver: "restaurant" });
      },
      [PUT]: problem(409, "version_conflict"),
    });
    await screen.findByRole("combobox", { name: "Who approves Kannada" });
    fireEvent.change(choice("Kannada"), { target: { value: "restaurant" } });
    expect((await within(row("Kannada")).findByRole("alert")).textContent).toContain(
      "Someone else changed this",
    );
    await waitFor(() => expect(reads).toBe(2));
    await waitFor(() => expect(choice("Kannada").value).toBe("restaurant"));
  });

  it("a failed save restores the choice and says so", async () => {
    mount({ [LIST]: languages(), [PUT]: problem(500, "internal") });
    await screen.findByRole("combobox", { name: "Who approves Kannada" });
    fireEvent.change(choice("Kannada"), { target: { value: "restaurant" } });
    expect((await within(row("Kannada")).findByRole("alert")).textContent).toContain(
      "could not be saved",
    );
    expect(choice("Kannada").value).toBe("menuly_team");
  });

  it("read-only without the capability", async () => {
    mount({ [LIST]: languages() }, { canSelect: false });
    await screen.findByRole("combobox", { name: "Who approves Kannada" });
    expect(choice("Kannada").disabled).toBe(true);
  });
});
