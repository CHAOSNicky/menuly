import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { useLayoutEffect, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { en } from "@menuly/i18n/en";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import { PriceEditor } from "./PriceEditor";
import type { PriceValue } from "./PriceEditor";
import type { Outcome } from "@menuly/dashboard-shell";
import { OWNER_CAPS, session } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

type Saved = Outcome<{ offers_off: string[]; offers_gone: string[] }>;
const ok: Saved = { ok: true, status: 200, code: undefined, errors: undefined, data: undefined };
const fail = (status: number, code?: string, errors?: Record<string, string>): Saved => ({
  ok: false,
  status,
  code,
  errors,
  data: undefined,
});

const half = { id: "e1", label_code: "half", label_custom: null, amount_paise: 6000 } as const;
const full = { id: "e2", label_code: "full", label_custom: null, amount_paise: 10000 } as const;

function editor(
  value: PriceValue,
  onSave: (body: unknown) => Promise<Saved>,
  onConflict?: () => void,
) {
  const { client } = scripted({ "GET /api/auth/session": session(OWNER_CAPS) });
  return renderAt(
    <AuthGate app="restaurant" client={client}>
      <PriceEditor
        value={value}
        dish="Filter Coffee"
        liveState="not_published"
        onSave={onSave}
        {...(onConflict ? { onConflict } : {})}
      />
    </AuthGate>,
    "/",
  );
}

const one: PriceValue = {
  priceMode: "listed",
  prices: [{ id: "e1", label_code: null, label_custom: null, amount_paise: 3000 }],
};

describe("price editor", () => {
  it("says that a saved price removed an offer", async () => {
    editor(one, () => Promise.resolve({ ...ok, data: { offers_off: [], offers_gone: ["e1"] } }));
    fireEvent.change(await screen.findByLabelText("Amount in rupees for price 1"), {
      target: { value: "20" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    expect(
      await screen.findByText(en["save.offer_removed"].replace("{dish}", "Filter Coffee")),
    ).toBeDefined();
  });

  it("price editor enforces 1–6 entries and labels with two or more", async () => {
    const onSave = vi.fn(() => Promise.resolve(ok));
    editor(one, onSave);
    expect(await screen.findByLabelText("Amount in rupees for price 1")).toHaveProperty(
      "value",
      "30",
    );
    // One entry may stay unlabelled and cannot be removed (1 is the minimum).
    expect(screen.queryByRole("button", { name: "Remove price 1" })).toBeNull();

    // A second price: now each needs a label.
    fireEvent.click(screen.getByRole("button", { name: "Add a price" }));
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 2"), {
      target: { value: "55.5" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    expect(
      (await screen.findAllByText("With two or more prices, each needs a label.")).length,
    ).toBe(2);
    expect(onSave).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText("Label for price 1"), { target: { value: "half" } });
    fireEvent.change(screen.getByLabelText("Label for price 2"), { target: { value: "custom" } });
    fireEvent.change(screen.getByLabelText("Custom label text for price 2"), {
      target: { value: "Family pack" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
    expect(onSave).toHaveBeenCalledWith({
      price_mode: "listed",
      prices: [
        { id: "e1", label_code: "half", label_custom: null, amount_paise: 3000 },
        { label_code: null, label_custom: "Family pack", amount_paise: 5550 },
      ],
    });
    expect(await screen.findByText("Prices saved.")).toBeDefined();

    // At most six: the sixth is the last one that can be added.
    for (let i = 0; i < 4; i++)
      fireEvent.click(screen.getByRole("button", { name: "Add a price" }));
    expect(screen.queryByRole("button", { name: "Add a price" })).toBeNull();
    expect(screen.getByText("You can add at most 6 prices.")).toBeDefined();
  });

  it("refuses a bad amount without sending it", async () => {
    const onSave = vi.fn(() => Promise.resolve(ok));
    editor(one, onSave);
    const amount = await screen.findByLabelText("Amount in rupees for price 1");
    for (const [text, message] of [
      ["1,200", "Enter an amount like 120 or 120.50."],
      ["0", "The amount must be more than ₹0."],
      ["1000000.01", "The amount cannot be more than ₹10,00,000."],
    ] as const) {
      fireEvent.change(amount, { target: { value: text } });
      fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
      expect(await screen.findByText(message)).toBeDefined();
    }
    expect(onSave).not.toHaveBeenCalled();
  });

  it("price on request hides the entries", async () => {
    const onSave = vi.fn(() => Promise.resolve(ok));
    editor(one, onSave);
    fireEvent.click(await screen.findByLabelText("Price on request"));
    expect(screen.queryByLabelText("Amount in rupees for price 1")).toBeNull();
    expect(screen.queryByRole("button", { name: "Add a price" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({ price_mode: "on_request", prices: [] }),
    );
    // Back to a listed price: an entry is there again.
    fireEvent.click(screen.getByLabelText("Listed price"));
    expect(screen.getByLabelText("Amount in rupees for price 1")).toBeDefined();
  });

  it("price editor reloads the row on 409", async () => {
    const onConflict = vi.fn();
    const onSave = vi.fn(() => Promise.resolve(fail(409, "version_conflict")));
    editor({ priceMode: "listed", prices: [half, full] }, onSave, onConflict);
    fireEvent.click(await screen.findByRole("button", { name: "Save prices" }));
    expect(
      await screen.findByText(
        "Someone else changed these prices. The latest prices are shown; try again.",
      ),
    ).toBeDefined();
    expect(onConflict).toHaveBeenCalledTimes(1);
  });

  it("maps the 422 errors map onto the rows", async () => {
    const onSave = vi.fn(() =>
      Promise.resolve(
        fail(422, "validation", {
          "prices[1].label": "label_duplicate",
          "prices[0].amount": "amount_invalid",
        }),
      ),
    );
    editor({ priceMode: "listed", prices: [half, full] }, onSave);
    fireEvent.click(await screen.findByRole("button", { name: "Save prices" }));
    expect(await screen.findByText("Each price needs a different label.")).toBeDefined();
    expect(screen.getByText("Enter an amount like 120 or 120.50.")).toBeDefined();
  });

  // A frame that shows new entries with the old rows lets a quick edit send the old entry IDs.
  it("shows the stored entries in the same frame as the value that brings them", async () => {
    const stored: PriceValue = {
      priceMode: "listed",
      prices: [{ id: "e9", label_code: null, label_custom: null, amount_paise: 4500 }],
    };
    const atCommit: string[] = [];
    function Page() {
      const [value, setValue] = useState(one);
      // A parent's layout effect runs in the same commit as the new value, before paint.
      useLayoutEffect(() => {
        const input = screen.getByLabelText<HTMLInputElement>("Amount in rupees for price 1");
        atCommit.push(input.value);
      }, [value]);
      return (
        <>
          <button type="button" onClick={() => setValue(stored)}>
            Reload
          </button>
          <PriceEditor
            value={value}
            dish="Filter Coffee"
            liveState="not_published"
            onSave={() => Promise.resolve(ok)}
          />
        </>
      );
    }
    const { client } = scripted({ "GET /api/auth/session": session(OWNER_CAPS) });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <Page />
      </AuthGate>,
      "/",
    );
    fireEvent.click(await screen.findByRole("button", { name: "Reload" }));
    expect(atCommit).toEqual(["30", "45"]);
  });
});
