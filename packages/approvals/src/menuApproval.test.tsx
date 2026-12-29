import { cleanup, configure, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "@menuly/auth-ui";
import { problem, renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { ReadOnlyContext } from "@menuly/dashboard-shell";
import { MenuApproval } from "./MenuApproval";
import { base, rid, session } from "./reviewFixtures";

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => cleanup());

const id = (n: number) => `00000000-0000-0000-0000-${String(n).padStart(12, "0")}`;
const CURRENT = `GET ${base}/onboarding-approvals/current`;
const APPROVE = `POST ${base}/onboarding-approvals/${id(1)}/approve`;
const BACK = `POST ${base}/onboarding-approvals/${id(1)}/request-changes`;

function dish(n: number, name: string, dietary: string) {
  return {
    id: id(20 + n),
    price_mode: "listed",
    prices: [{ id: id(30 + n), label_code: "half", label_custom: null, amount_paise: 6000 }],
    availability: "available",
    unavailable_display: null,
    visibility: "visible",
    revision: {
      revision_id: id(40 + n),
      target_id: id(50 + n),
      content_sha256: String(n).repeat(64),
      content: {
        name_en: name,
        description_en: null,
        ingredients_en: ["rice"],
        portion_en: null,
        dietary_class: "veg",
        jain_friendly: false,
        vegan: false,
        allergen_state: "contains",
        allergen_codes: ["milk"],
        offers: [],
        offer_valid_from: null,
        offer_valid_to: null,
        cook_minutes: null,
        spice_level: null,
        serves_min: null,
        serves_max: null,
        calories_kcal: null,
        highlight: null,
        pairs_with: [],
      },
      dietary_state: dietary,
    },
    translations: [
      {
        id: id(60 + n),
        target_id: id(70 + n),
        locale: "kn",
        content_sha256: "a".repeat(64),
        text: { name: `ದೋಸೆ ${n}`, description: "", portion: "", ingredients: [] },
      },
    ],
    photo: null as { id: string; target_id: string | null } | null,
  };
}

const approval = (sha = "f") => ({
  body: {
    id: id(1),
    title: "Menu",
    state: "sent_to_owner",
    kind: "onboarding",
    locale: null,
    assigned_to: null,
    sent_at: "2026-12-23T04:00:00Z",
    first_viewed_at: null,
    closed_at: null,
    created_at: "2026-12-23T04:00:00Z",
    version: 1,
    target_count: 4,
    pending_count: 4,
    approved_count: 0,
    changes_requested_count: 0,
    menu_sha256: sha.repeat(64),
    tax_display: "not_specified",
    unavailable_default: "hide",
    languages: ["en", "kn"],
    categories: [
      {
        id: id(10),
        name: "Breakfast",
        visibility: "visible",
        translations: [],
        dishes: [dish(1, "Masala Dosa", "needed"), dish(2, "Idli", "needed")],
      },
    ],
    labels: [],
    branding: null as Record<string, unknown> | null,
  },
});

// A waiting version of the branding with a new logo and cover.
const branding = () => ({
  revision_id: id(80),
  target_id: id(81),
  state: "waiting",
  content_sha256: "b".repeat(64),
  display_name: "Idli House",
  slogan: "Hot and fresh",
  description: "Food from our kitchen",
  template: "blossom",
  main_colour: "#2f5d3a",
  accent_colour: "",
  effects: true,
  logo: id(82),
  cover: id(83),
  google_rating: "4.5",
  google_reviews: 120,
  translations: [
    {
      id: id(84),
      target_id: id(85),
      locale: "kn",
      content_sha256: "c".repeat(64),
      text: { name: "ಇಟುಇ ಮನೆ", description: "", portion: "ತಾಜಾ", ingredients: [] },
    },
  ],
});

function withBranding(over: Record<string, unknown> = {}) {
  const waiting = approval();
  waiting.body.branding = { ...branding(), ...over };
  return waiting;
}

const CAPS = [
  "content.approve",
  "content.dietary_attributes.set",
  "photos.approve",
  "photos.rights.confirm",
];

function mount(
  routes: Record<string, Reply | ((s: { body: unknown }) => Reply)>,
  caps: string[] = CAPS,
  readOnly = false,
) {
  const { client, seen } = scripted({
    "GET /api/auth/session": session("restaurant", "en", caps),
    [CURRENT]: approval(),
    ...routes,
  });
  renderAt(
    <AuthGate app="restaurant" client={client}>
      <ReadOnlyContext.Provider value={readOnly}>
        <MenuApproval rid={rid} itemPath={(i) => `/menu/items/${i}`} />
      </ReadOnlyContext.Provider>
    </AuthGate>,
    "/",
  );
  return seen;
}

describe("approving the whole menu", () => {
  it("the whole menu is shown by category with prices and translations", async () => {
    mount({});
    expect(await screen.findByRole("heading", { name: "Breakfast" })).toBeDefined();
    expect(screen.getByText(/^Check every dish, price, photo and translation\./)).toBeDefined();
    expect(screen.getByRole("heading", { name: "Masala Dosa" })).toBeDefined();
    expect(screen.getAllByText("Half ₹60")).toHaveLength(2);
    expect(screen.getByText("ದೋಸೆ 1")).toBeDefined();
  });

  it("offers, hidden and sold-out dishes and the menu settings are shown", async () => {
    const waiting = approval();
    const category = waiting.body.categories[0];
    const first = category?.dishes[0];
    if (!category || !first) throw new Error("fixture");
    category.visibility = "hidden";
    first.availability = "unavailable";
    const content = first.revision.content as Record<string, unknown>;
    content.offers = [{ price_entry_id: id(31), amount_paise: 4500 }];
    content.offer_valid_to = "2027-01-01T04:30:00Z";
    mount({ [CURRENT]: waiting });
    expect(await screen.findByText("Offer: Half ₹45")).toBeDefined();
    expect(screen.getByText(/^Offer until 1 Jan 2027/)).toBeDefined();
    expect(screen.getByText("Hidden")).toBeDefined();
    expect(screen.getByText("Unavailable")).toBeDefined();
    expect(
      screen.getByText("Tax not specified. When a dish is sold out: Hide from the menu"),
    ).toBeDefined();
  });

  it("diet and allergen details are listed apart, each with a tick", async () => {
    mount({});
    expect(
      await screen.findAllByRole("checkbox", { name: /These details are right/ }),
    ).toHaveLength(2);
    expect(screen.getAllByText("Diet and allergen details")).toHaveLength(2);
  });

  it("a read-only restaurant gets no tick, comment, correction or button", async () => {
    mount({ [CURRENT]: withBranding() }, CAPS, true);
    expect(await screen.findByRole("heading", { name: "Masala Dosa" })).toBeDefined();
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
    expect(screen.queryAllByRole("button")).toHaveLength(0);
    expect(screen.queryByRole("link", { name: /Correct/ })).toBeNull();
    expect(screen.queryByText(/stay unconfirmed|Approve covers/)).toBeNull();
  });

  it("Approve says how many details stay unconfirmed and lets the person go on", async () => {
    const seen = mount({ [APPROVE]: { status: 204 } });
    fireEvent.click(await screen.findByRole("checkbox", { name: /right: Masala Dosa/ }));
    expect(screen.getByText(/details of 1 dishes stay unconfirmed/)).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText("The menu is approved.")).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      menu_sha256: "f".repeat(64),
      dietary: [{ revision_id: id(41), content_sha256: "1".repeat(64) }],
    });
  });

  it("a comment on one dish sends the menu back", async () => {
    const seen = mount({ [BACK]: { status: 204 } });
    fireEvent.click(await screen.findByRole("button", { name: "Ask for changes" }));
    expect(
      screen.getByText("Write a comment on at least one dish, photo or translation."),
    ).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Add a comment on Idli" }));
    fireEvent.change(screen.getByLabelText("Comment on Idli"), {
      target: { value: "Two pieces, not three" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Ask for changes" }));
    expect(await screen.findByText(/Your comments were sent/)).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      comments: [{ target_id: id(52), comment: "Two pieces, not three" }],
    });
  });

  it("a changed menu reloads and says so", async () => {
    let reads = 0;
    mount({
      [CURRENT]: () => {
        reads += 1;
        return approval();
      },
      [APPROVE]: problem(409, "content_changed"),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText(/The menu changed while you were looking/)).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
  });

  it("shows the details of a dish, with the paired dishes by name", async () => {
    const waiting = approval();
    const first = waiting.body.categories[0]?.dishes[0];
    if (!first) throw new Error("fixture");
    Object.assign(first.revision.content, {
      cook_minutes: 20,
      spice_level: 3,
      highlight: "top_pick",
      pairs_with: [id(22)],
    });
    mount({ [CURRENT]: waiting });
    expect(
      await screen.findByText(
        "Cooking time (minutes): 20 · Spice level: Medium-hot · Mark: Top pick · Pairs well with: Idli",
      ),
    ).toBeDefined();
  });

  it("says when a diner would see no dish on the menu", async () => {
    mount({ [APPROVE]: problem(409, "menu_empty") });
    fireEvent.click(await screen.findByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText(/No dish would show on the menu, so it cannot/)).toBeDefined();
  });

  it("says when a dish has to be saved again first", async () => {
    mount({ [APPROVE]: problem(409, "draft_save_again") });
    fireEvent.click(await screen.findByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText(/has to be saved again/)).toBeDefined();
  });

  it("Correct it yourself opens the dish", async () => {
    mount({});
    const link = await screen.findByRole("link", { name: "Correct it yourself: Idli" });
    expect(link.getAttribute("href")).toBe(`/menu/items/${id(22)}`);
  });

  it("says when nothing is waiting", async () => {
    mount({ [CURRENT]: problem(404, "not_found") });
    expect(await screen.findByText("No menu is waiting for your approval.")).toBeDefined();
    expect(within(document.body).queryByRole("button", { name: "Approve and publish" })).toBeNull();
  });
});

const TICK = "The photos match our dishes, and we may use the photos we sent.";

// Masala Dosa has a photo that waits, Idli an approved one, Vada none.
function withPhotos(waiting = true) {
  const menu = approval();
  const dishes = menu.body.categories[0]?.dishes;
  const [first, second] = dishes ?? [];
  if (!dishes || !first || !second) throw new Error("fixture");
  first.photo = { id: id(81), target_id: waiting ? id(91) : null };
  second.photo = { id: id(82), target_id: null };
  dishes.push(dish(3, "Vada", "none"));
  return menu;
}

describe("photos in the approval of the menu", () => {
  it("each dish shows its photo, and nothing where it has none", async () => {
    mount({ [CURRENT]: withPhotos() });
    const first = await screen.findByRole("img", { name: "Photo of Masala Dosa" });
    expect(first.getAttribute("src")).toBe(`${base}/photo-versions/${id(81)}/image?w=640`);
    expect(first.getAttribute("srcset")).toContain(`${id(81)}/image?w=1280 1280w`);
    expect(first.getAttribute("loading")).toBe("lazy");
    expect(screen.getByRole("img", { name: "Photo of Idli" })).toBeDefined();
    expect(screen.getAllByRole("img")).toHaveLength(2);
  });

  it("only a waiting photo has its own comment box, and its comment sends the menu back", async () => {
    const seen = mount({ [CURRENT]: withPhotos(), [BACK]: { status: 204 } });
    fireEvent.click(
      await screen.findByRole("button", { name: "Add a comment on the photo of Masala Dosa" }),
    );
    expect(screen.queryByRole("button", { name: /comment on the photo of Idli/ })).toBeNull();
    fireEvent.change(screen.getByLabelText("Comment on the photo of Masala Dosa"), {
      target: { value: "This is another dish" },
    });
    // Sending back needs no tick.
    fireEvent.click(screen.getByRole("button", { name: "Ask for changes" }));
    expect(await screen.findByText(/Your comments were sent/)).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      comments: [{ target_id: id(91), comment: "This is another dish" }],
    });
  });

  it("Approve without the tick puts the message at the tick and sends nothing", async () => {
    const seen = mount({ [CURRENT]: withPhotos(), [APPROVE]: { status: 204 } });
    const tick = await screen.findByRole("checkbox", { name: TICK });
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    const message = await screen.findByText("Tick this to approve the menu.");
    expect(tick.getAttribute("aria-invalid")).toBe("true");
    expect(tick.getAttribute("aria-describedby")).toBe(message.id);
    expect(document.activeElement).toBe(tick);
    expect(seen.filter((s) => s.method === "POST")).toHaveLength(0);

    fireEvent.click(tick);
    expect(screen.queryByText("Tick this to approve the menu.")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText("The menu is approved.")).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      menu_sha256: "f".repeat(64),
      dietary: [],
      photos_confirmed: true,
    });
  });

  it("with no photo waiting there is no tick, and none is sent", async () => {
    const seen = mount({ [CURRENT]: withPhotos(false), [APPROVE]: { status: 204 } });
    await screen.findByRole("img", { name: "Photo of Masala Dosa" });
    expect(screen.queryByRole("checkbox", { name: TICK })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText("The menu is approved.")).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).not.toHaveProperty("photos_confirmed");
  });

  it("a person who may not confirm photos sees no tick and is told so", async () => {
    mount({ [CURRENT]: withPhotos(), [APPROVE]: problem(403, "forbidden_capability") }, [
      "content.approve",
    ]);
    await screen.findByRole("img", { name: "Photo of Masala Dosa" });
    expect(screen.queryByRole("checkbox", { name: TICK })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "You do not have permission to change this item.",
    );
  });

  it("asking for changes takes away the message at the tick", async () => {
    mount({ [CURRENT]: withPhotos() });
    const tick = await screen.findByRole("checkbox", { name: TICK });
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText("Tick this to approve the menu.")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Ask for changes" }));
    expect(screen.queryByText("Tick this to approve the menu.")).toBeNull();
    expect(tick.getAttribute("aria-invalid")).toBeNull();
    expect(tick.getAttribute("aria-describedby")).toBeNull();
  });

  it("the tick is given again after the menu changed", async () => {
    let reads = 0;
    mount({
      [CURRENT]: () => {
        reads += 1;
        return withPhotos();
      },
      [APPROVE]: problem(409, "content_changed"),
    });
    fireEvent.click(await screen.findByRole("checkbox", { name: TICK }));
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText(/The menu changed while you were looking/)).toBeDefined();
    await waitFor(() => expect(reads).toBe(2));
    await waitFor(() =>
      expect(screen.getByRole<HTMLInputElement>("checkbox", { name: TICK }).checked).toBe(false),
    );
  });
});

describe("the branding in the approval", () => {
  it("shows the name, the words, the look and the pictures", async () => {
    mount({ [CURRENT]: withBranding() });
    const section = (
      await screen.findByRole("heading", { level: 2, name: "Name, logo and look" })
    ).closest("section") as HTMLElement;
    for (const text of [
      "Idli House",
      "Slogan: Hot and fresh",
      "Food from our kitchen",
      "Design: Blossom",
      "Main colour: #2f5d3a",
      "Second colour: the design's own",
      "Moving effects are on",
      "Google rating 4.5 (120 reviews)",
      "ಇಟುಇ ಮನೆ",
      "ತಾಜಾ",
    ]) {
      expect(within(section).getByText(text)).toBeDefined();
    }
    expect(within(section).getByRole("img", { name: "Logo of Idli House" })).toHaveProperty(
      "src",
      expect.stringContaining(`${base}/branding/pictures/${id(82)}/image?width=384`),
    );
    expect(within(section).getByRole("img", { name: "Cover picture of Idli House" })).toBeDefined();
  });

  it("no section without branding", async () => {
    mount({});
    await screen.findByRole("heading", { name: "Breakfast" });
    expect(screen.queryByRole("heading", { name: "Name, logo and look" })).toBeNull();
  });

  it("new pictures need the tick", async () => {
    const seen = mount({ [CURRENT]: withBranding(), [APPROVE]: { status: 204 } });
    const tick = await screen.findByRole("checkbox", {
      name: "These pictures are ours to use. The cover shows our own food or place.",
    });
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(screen.getByText("Tick this to approve the menu.")).toBeDefined();
    expect(seen.filter((s) => s.method === "POST")).toHaveLength(0);
    fireEvent.click(tick);
    fireEvent.click(screen.getByRole("button", { name: "Approve and publish" }));
    expect(await screen.findByText("The menu is approved.")).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toMatchObject({ photos_confirmed: true });
  });

  it("approved branding asks for no tick", async () => {
    mount({ [CURRENT]: withBranding({ target_id: null, state: "approved" }) });
    await screen.findByRole("heading", { level: 2, name: "Name, logo and look" });
    expect(screen.queryByRole("checkbox", { name: /pictures are ours/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Add a comment on Idli House" })).toBeNull();
  });

  it("a comment on the branding sends the menu back", async () => {
    const seen = mount({ [CURRENT]: withBranding(), [BACK]: { status: 204 } });
    fireEvent.click(await screen.findByRole("button", { name: "Add a comment on Idli House" }));
    fireEvent.change(screen.getByLabelText("Comment on Idli House"), {
      target: { value: "Old logo" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Ask for changes" }));
    expect(await screen.findByText(/Your comments were sent/)).toBeDefined();
    expect(seen.find((s) => s.method === "POST")?.body).toEqual({
      comments: [{ target_id: id(81), comment: "Old logo" }],
    });
  });
});
