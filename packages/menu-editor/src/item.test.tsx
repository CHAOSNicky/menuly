import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { ItemForm } from "./ItemForm";
import { base, cat, item, menu, OWNER_CAPS, rid, session } from "./fixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

function form(
  routes: Record<string, Reply | ((seen: { body: unknown }) => Reply)>,
  props: { itemId?: string; caps?: string[]; onSaved?: (id: string) => void } = {},
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": session(props.caps ?? OWNER_CAPS),
    [`GET ${base}/menu`]: { body: menu() },
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <ItemForm
        rid={rid}
        api="restaurant"
        {...(props.itemId ? { itemId: props.itemId } : {})}
        {...(props.onSaved ? { onSaved: props.onSaved } : {})}
        backTo="/menu"
      />
    </AuthGate>,
    "/",
  );
  return seen;
}

describe("item form", () => {
  it('item form saves a draft and shows "Draft, not yet approved"', async () => {
    const seen = form(
      {
        [`POST ${base}/items/${item.dosa}/revisions`]: (s) => ({
          body: {
            revision_id: "r",
            revision_no: 1,
            version: 2,
            content: (s.body as { content: object }).content,
            provenance: {},
          },
        }),
      },
      { itemId: item.dosa },
    );
    expect(await screen.findByText("Draft, not yet approved")).toBeDefined();
    expect(screen.getByRole("button", { name: "Save as Draft" })).toBeDefined();
    expect(screen.queryByRole("button", { name: /approve/i })).toBeNull();

    fireEvent.change(await screen.findByLabelText("Description"), {
      target: { value: "Crisp, with chutney" },
    });
    fireEvent.change(screen.getByLabelText("Ingredients, one per line"), {
      target: { value: "rice\n urad dal \n\npotato" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save as Draft" }));
    expect(await screen.findByText("Draft saved.")).toBeDefined();
    const post = seen.find((s) => s.method === "POST");
    expect(post?.body).toEqual({
      action: "save_draft",
      draft_id: "00000000-0000-0000-0000-000000000900",
      version: 1,
      content: {
        name_en: "Masala Dosa",
        description_en: "Crisp, with chutney",
        portion_en: null,
        ingredients_en: ["rice", "urad dal", "potato"],
        dietary_class: "veg",
        jain_friendly: false,
        vegan: false,
        allergen_state: "contains",
        allergen_codes: ["milk"],
        offers: [],
        offer_valid_from: null,
        offer_valid_to: null,
      },
    });
    expect(post?.csrf).toBe("CHANGE_ME_token");
  });

  it("field errors map from the 422 errors map", async () => {
    form(
      {
        [`POST ${base}/items/${item.dosa}/revisions`]: problem(422, "validation", {
          name_en: "name_required",
          "ingredients_en[1]": "ingredient_duplicate",
          vegan: "vegan_conflict",
        }),
      },
      { itemId: item.dosa },
    );
    fireEvent.change(await screen.findByLabelText("Name"), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "Save as Draft" }));
    expect(await screen.findByText("Enter a name.")).toBeDefined();
    expect(screen.getByText("An ingredient is listed twice.")).toBeDefined();
    expect(screen.getByText("A Vegan item cannot contain milk or eggs.")).toBeDefined();
    expect(screen.queryByText("Draft saved.")).toBeNull();
  });

  it("a 409 reloads the item and says so", async () => {
    let reads = 0;
    form(
      {
        [`GET ${base}/menu`]: () => {
          reads += 1;
          return { body: menu() };
        },
        [`POST ${base}/items/${item.dosa}/revisions`]: problem(409, "version_conflict"),
      },
      { itemId: item.dosa },
    );
    fireEvent.click(await screen.findByRole("button", { name: "Save as Draft" }));
    expect(
      await screen.findByText(
        "Someone else saved this item. The latest version is shown; try again.",
      ),
    ).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
  });

  it("not provided is never shown as none", async () => {
    form({}, { itemId: item.special });
    const notProvided = (await screen.findByLabelText(
      "Allergen information not provided",
    )) as HTMLInputElement;
    expect(notProvided.checked).toBe(true);
    expect(
      (screen.getByLabelText("None, confirmed by the restaurant") as HTMLInputElement).checked,
    ).toBe(false);
    // The codes appear only for "Contains".
    expect(screen.queryByLabelText("Milk")).toBeNull();
    fireEvent.click(screen.getByLabelText("Contains"));
    expect(screen.getByLabelText("Milk")).toBeDefined();
    fireEvent.click(screen.getByLabelText("None, confirmed by the restaurant"));
    expect(screen.queryByLabelText("Milk")).toBeNull();
  });

  it("Jain-friendly and Vegan need Veg", async () => {
    form({}, { itemId: item.coffee });
    const jain = (await screen.findByLabelText("Jain-friendly")) as HTMLInputElement;
    const vegan = screen.getByLabelText("Vegan") as HTMLInputElement;
    expect(jain.disabled).toBe(true);
    expect(vegan.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Dietary class"), { target: { value: "veg" } });
    expect(jain.disabled).toBe(false);
    fireEvent.click(jain);
    expect(jain.checked).toBe(true);
    fireEvent.change(screen.getByLabelText("Dietary class"), { target: { value: "non_veg" } });
    expect(jain.checked).toBe(false);
    expect(jain.disabled).toBe(true);
  });

  it("creates an item with its prices and the first draft", async () => {
    const onSaved = vi.fn();
    const seen = form(
      {
        [`POST ${base}/items`]: { status: 201, body: { id: "new-id", version: 1 } },
      },
      { onSaved },
    );
    fireEvent.change(await screen.findByLabelText("Category"), {
      target: { value: cat.beverages },
    });
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Tender Coconut" } });
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "45" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create item" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith("new-id"));
    const post = seen.find((s) => s.method === "POST");
    expect(post?.body).toMatchObject({
      category_id: cat.beverages,
      price_mode: "listed",
      prices: [{ label_code: null, label_custom: null, amount_paise: 4500 }],
      content: { name_en: "Tender Coconut", allergen_state: "not_provided", allergen_codes: [] },
    });
  });

  it("saves the prices twice in a row with the version and IDs the first save returned", async () => {
    let puts = 0;
    const seen = form(
      {
        [`PUT ${base}/items/${item.coffee}/prices`]: () => {
          puts += 1;
          return {
            body: {
              version: puts + 1,
              price_mode: "listed",
              prices: [
                {
                  id: "new-entry",
                  label_code: null,
                  label_custom: null,
                  amount_paise: 3500 * puts,
                },
              ],
            },
          };
        },
      },
      { itemId: item.coffee },
    );
    const amount = await screen.findByLabelText("Amount in rupees for price 1");
    fireEvent.change(amount, { target: { value: "35" } });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    expect(await screen.findByText("Prices saved.")).toBeDefined();
    fireEvent.change(screen.getByLabelText("Amount in rupees for price 1"), {
      target: { value: "70" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save prices" }));
    await waitFor(() => expect(seen.filter((s) => s.method === "PUT")).toHaveLength(2));
    expect(seen.filter((s) => s.method === "PUT")[1]?.body).toEqual({
      price_mode: "listed",
      prices: [{ id: "new-entry", label_code: null, label_custom: null, amount_paise: 7000 }],
      version: 2,
    });
  });

  it("a user without draft rights sees no form fields", async () => {
    form({}, { itemId: item.dosa, caps: ["dashboard.view", "catalog.price.update"] });
    expect(
      await screen.findByText("You do not have permission to change this item."),
    ).toBeDefined();
    expect(screen.queryByRole("button", { name: "Save as Draft" })).toBeNull();
  });
});
