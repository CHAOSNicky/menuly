import type { ReactNode } from "react";
import { Link, NavLink, matchPath, useLocation } from "react-router";
import { useT } from "@menuly/i18n";
import { LanguageSwitch, LogoutButton } from "@menuly/auth-ui";
import type { ShellRoute } from "./routes";
import { useSession } from "./session";
import type { Session } from "./session";
import "./shell.css";

const RESTAURANT_PATH = "/r/:rid/*";

function isRestaurantRoute(route: ShellRoute): boolean {
  return (
    (route.scope ?? (route.path.includes(":rid") ? "restaurant" : "internal")) === "restaurant"
  );
}

function holds(session: Session, route: ShellRoute, rid: string | undefined): boolean {
  if (route.capability === undefined) return true;
  if (isRestaurantRoute(route)) {
    const open = session.memberships.find((m) => m.restaurant_id === rid);
    return open?.capabilities.includes(route.capability) ?? false;
  }
  return session.internal_capabilities.includes(route.capability);
}

// The routes the navigation lists for this session on this page.
function navigation(
  routes: ShellRoute[],
  session: Session,
  rid: string | undefined,
): { to: string; route: ShellRoute }[] {
  const items: { to: string; route: ShellRoute }[] = [];
  for (const route of routes) {
    if (route.navKey === undefined) continue;
    if (route.path.includes(":rid") && rid === undefined) continue;
    if (!holds(session, route, rid)) continue;
    items.push({ to: route.path.replace(":rid", rid ?? ""), route });
  }
  return items;
}

export function ShellLayout({ routes, children }: { routes: ShellRoute[]; children: ReactNode }) {
  const t = useT();
  const { session } = useSession();
  const { pathname } = useLocation();
  const rid = matchPath(RESTAURANT_PATH, pathname)?.params.rid;
  const open = session.memberships.find((m) => m.restaurant_id === rid);
  const items = navigation(routes, session, rid);
  return (
    <div className="shell-page">
      <a className="shell-skip" href="#shell-main">
        {t("shell.skip")}
      </a>
      <header className="shell-header">
        <Link to="/" className="shell-brand">
          Menuly
        </Link>
        {open ? (
          <span className="shell-restaurant">
            {t("shell.restaurant_label", { name: open.display_name })}
          </span>
        ) : null}
        <nav aria-label={t("shell.nav.label")}>
          <ul className="shell-nav">
            {items.map(({ to, route }) => (
              <li key={route.path}>
                <NavLink to={to} end>
                  {t(route.navKey as NonNullable<ShellRoute["navKey"]>)}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className="shell-account">
          <Link to="/account">{t("shell.account.link")}</Link>
          <LanguageSwitch />
          <LogoutButton />
        </div>
      </header>
      <main id="shell-main" className="shell-main">
        {children}
      </main>
    </div>
  );
}
