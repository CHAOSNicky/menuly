import { request } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";
import { APP_ORIGIN, SEED_PASSWORD } from "./env";

interface Membership {
  restaurant_id: string;
}

// A signed-in API session of a restaurant user, for steps whose screens a later
// task builds (inviting a member, T6). Same rules as the browser: the exact
// Origin, the CSRF header and the session cookie.
export class OwnerApi {
  private constructor(
    private readonly ctx: APIRequestContext,
    private readonly csrf: string,
    readonly restaurantId: string,
  ) {}

  static async login(email: string): Promise<OwnerApi> {
    const ctx = await request.newContext({ baseURL: APP_ORIGIN, ignoreHTTPSErrors: true });
    const login = await ctx.post("/api/auth/login", {
      headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": "1" },
      data: { email, password: SEED_PASSWORD },
    });
    if (!login.ok()) throw new Error(`API login failed: ${login.status()}`);
    const { csrf_token: csrf } = (await login.json()) as { csrf_token: string };
    const session = await ctx.get("/api/auth/session");
    const { memberships } = (await session.json()) as { memberships: Membership[] };
    const first = memberships[0];
    if (!first) throw new Error("the user has no restaurant");
    return new OwnerApi(ctx, csrf, first.restaurant_id);
  }

  async invite(
    email: string,
    fullName: string,
    role: "manager" | "staff",
    uiLocale?: "en" | "kn" | "hi" | "ta",
  ): Promise<void> {
    const response = await this.ctx.post(`/api/restaurants/${this.restaurantId}/members`, {
      headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf },
      data: { email, full_name: fullName, role, ui_locale: uiLocale },
    });
    if (response.status() !== 201) throw new Error(`invite failed: ${response.status()}`);
  }

  // Adds tables and answers with the link each one's QR code holds.
  async addTables(labels: string[]): Promise<string[]> {
    const response = await this.ctx.post(`/api/restaurants/${this.restaurantId}/tables`, {
      headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf },
      data: { labels },
    });
    if (response.status() !== 201) throw new Error(`adding tables failed: ${response.status()}`);
    const { tables } = (await response.json()) as { tables: { url: string }[] };
    return tables.map((t) => t.url);
  }

  // From the default setting: only Owner and Managers cancel an ordered dish.
  async onlyManagersCancel(): Promise<void> {
    const response = await this.ctx.put(
      `/api/restaurants/${this.restaurantId}/ordering-settings/cancel-rule`,
      {
        headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf },
        data: { cancel_rule: "managers", from: "until_cooking" },
      },
    );
    if (!response.ok()) throw new Error(`the cancel rule failed: ${response.status()}`);
  }

  // Gives this Staff member Counter access.
  async giveCounterAccess(email: string): Promise<void> {
    const headers = { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf };
    const listed = await this.ctx.get(`/api/restaurants/${this.restaurantId}/members`);
    const { members } = (await listed.json()) as { members: { id: string; email: string }[] };
    const id = members.find((m) => m.email === email)?.id;
    const response = await this.ctx.put(
      `/api/restaurants/${this.restaurantId}/counter-access/${id}`,
      { headers, data: { is_on: true, from: false } },
    );
    if (!response.ok()) throw new Error(`Counter access failed: ${response.status()}`);
  }

  // Switches ordering at tables on, from a restaurant that never had it.
  async startOrdering(): Promise<void> {
    const response = await this.ctx.put(`/api/restaurants/${this.restaurantId}/ordering-settings`, {
      headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf },
      data: {
        ordering_on: true,
        order_route: "staff_first",
        from: { ordering_on: false, order_route: "staff_first" },
      },
    });
    if (!response.ok()) throw new Error(`switching ordering on failed: ${response.status()}`);
  }

  async setKitchenLanguage(to: "en" | "kn" | "hi" | "ta"): Promise<void> {
    const path = `/api/restaurants/${this.restaurantId}/ordering-settings`;
    const now = (await (await this.ctx.get(path)).json()) as { kitchen_locale: string };
    const response = await this.ctx.put(`${path}/kitchen-locale`, {
      headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf },
      data: { kitchen_locale: to, from: now.kitchen_locale },
    });
    if (!response.ok()) throw new Error(`the kitchen language failed: ${response.status()}`);
  }

  async dispose(): Promise<void> {
    await this.ctx.dispose();
  }
}
