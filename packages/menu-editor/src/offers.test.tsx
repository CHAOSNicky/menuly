import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { problem } from "@menuly/auth-ui/testing";
import { base, id, item, menu, setDraft } from "./fixtures";
import { renderForm } from "./testForm";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const SAVE = `POST ${base}/items/${item.dosa}/revisions`;
const saved = (s: { body: unknown }) => ({
  body: {
    revision_id: id(900),
    revision_no: 1,
    version: 2,
    state: "draft",
    review_comment: null,
    content_sha256: "b".repeat(64),
    content: (s.body as { content: object }).content,
    provenance: {},
  },
});

describe("offers", () => {
  it("offer must be below the price", async () => {
    const seen = renderForm({ [SAVE]: saved }, { itemId: item.dosa });
    fireEvent.change(await screen.findByLabelText("Offer price in rupees: Half"), {
      target: { value: "60" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save as Draft" }));
    expect(
      await screen.findByText("The offer price must be lower than the regular price."),
    ).toBeDefined();
    expect(seen.some((s) => s.method === "POST")).toBe(false);
  });

  it("offers hidden for price on request", async () => {
    renderForm({}, { itemId: item.special });
    await screen.findByLabelText("Name");
    expect(screen.queryByText("Offer prices")).toBeNull();
    expect(screen.queryByLabelText(/Offer price in rupees/)).toBeNull();
    expect(screen.queryByLabelText("Offer starts (India time)")).toBeNull();
  });

  it("saves one offer per price entry, keyed by the entry, with the dates read in India time", async () => {
    const seen = renderForm({ [SAVE]: saved }, { itemId: item.dosa });
    fireEvent.change(await screen.findByLabelText("Offer price in rupees: Full"), {
      target: { value: "89.50" },
    });
    fireEvent.change(screen.getByLabelText("Offer starts (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Offer ends (India time)"), {
      target: { value: "2026-12-27T00:00" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save as Draft" }));
    await screen.findByText("Draft saved.");
    const body = seen.find((s) => s.method === "POST")?.body as {
      content: Record<string, unknown>;
    };
    expect(body.content["offers"]).toEqual([{ price_entry_id: id(302), amount_paise: 8950 }]);
    expect(body.content["offer_valid_from"]).toBe("2026-12-20T05:00:00Z");
    expect(body.content["offer_valid_to"]).toBe("2026-12-26T18:30:00Z");
  });

  it("shows the saved offers and dates of the draft", async () => {
    const m = setDraft(menu(), item.dosa, {
      content: {
        offers: [{ price_entry_id: id(301), amount_paise: 5000 }],
        offer_valid_from: "2026-12-19T20:30:00Z",
        offer_valid_to: "2026-12-26T18:30:00Z",
      },
    });
    renderForm({}, { itemId: item.dosa, menuBody: m });
    const half = (await screen.findByLabelText("Offer price in rupees: Half")) as HTMLInputElement;
    expect(half.value).toBe("50");
    expect((screen.getByLabelText("Offer price in rupees: Full") as HTMLInputElement).value).toBe(
      "",
    );
    expect((screen.getByLabelText("Offer starts (India time)") as HTMLInputElement).value).toBe(
      "2026-12-20T02:00",
    );
    expect((screen.getByLabelText("Offer ends (India time)") as HTMLInputElement).value).toBe(
      "2026-12-27T00:00",
    );
  });

  it("maps the server's offer field errors to the offer rows and the dates", async () => {
    renderForm(
      {
        [SAVE]: problem(422, "validation", {
          "offers[0].amount_paise": "offer_not_below_price",
          offer_valid_to: "offer_dates_invalid",
        }),
      },
      { itemId: item.dosa },
    );
    fireEvent.change(await screen.findByLabelText("Offer price in rupees: Full"), {
      target: { value: "50" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save as Draft" }));
    expect(
      await screen.findByText("The offer price must be lower than the regular price."),
    ).toBeDefined();
    expect(screen.getByText("The end must be after the start.")).toBeDefined();
    expect(screen.getByLabelText("Offer price in rupees: Full").getAttribute("aria-invalid")).toBe(
      "true",
    );
  });

  it("the offer fields are named by their visible labels in Kannada", async () => {
    renderForm({}, { itemId: item.dosa, locale: "kn" });
    expect(await screen.findByLabelText("ಆಫರ್ ಬೆಲೆ, ರೂಪಾಯಿಗಳಲ್ಲಿ: ಅರ್ಧ")).toBeDefined();
    expect(screen.getByLabelText("ಆಫರ್ ಆರಂಭ (ಭಾರತೀಯ ಸಮಯ)")).toBeDefined();
    await waitFor(() => expect(screen.getByLabelText("ಆಫರ್ ಅಂತ್ಯ (ಭಾರತೀಯ ಸಮಯ)")).toBeDefined());
  });
});
