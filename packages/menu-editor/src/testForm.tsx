import type { UILocale } from "@menuly/i18n";
import { AuthGate } from "@menuly/auth-ui";
import { renderAt, scripted } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";
import { ItemForm } from "./ItemForm";
import type { MenuApiKind } from "./menuApi";
import { adminBase, adminSession, base, menu, OWNER_CAPS, rid, session } from "./fixtures";

export type Routes = Record<string, Reply | ((seen: { body: unknown }) => Reply)>;

// Renders the item form of one item for a restaurant user (`caps`) or a Menuly team
// member (`api: "admin"`, `caps` are the internal capabilities). Test helper.
export function renderForm(
  routes: Routes,
  props: {
    itemId?: string;
    caps?: string[];
    api?: MenuApiKind;
    locale?: UILocale;
    menuBody?: unknown;
  } = {},
) {
  const api = props.api ?? "restaurant";
  const locale = props.locale ?? "en";
  const prefix = api === "admin" ? adminBase : base;
  const { client, seen } = scripted({
    "GET /api/auth/session":
      api === "admin"
        ? adminSession(props.caps ?? [], locale)
        : session(props.caps ?? OWNER_CAPS, locale),
    [`GET ${prefix}/menu`]: { body: props.menuBody ?? menu() },
    ...routes,
  });
  renderAt(
    <AuthGate app={api === "admin" ? "admin" : "restaurant"} client={client}>
      <ItemForm
        rid={rid}
        api={api}
        {...(props.itemId ? { itemId: props.itemId } : {})}
        backTo="/menu"
      />
    </AuthGate>,
    "/",
    locale,
  );
  return seen;
}
