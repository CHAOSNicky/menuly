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

  async addTables(labels: string[]): Promise<void> {
    const response = await this.ctx.post(`/api/restaurants/${this.restaurantId}/tables`, {
      headers: { Origin: APP_ORIGIN, "X-Menuly-CSRF": this.csrf },
      data: { labels },
    });
    if (response.status() !== 201) throw new Error(`adding tables failed: ${response.status()}`);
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

  async dispose(): Promise<void> {
    await this.ctx.dispose();
  }
}
