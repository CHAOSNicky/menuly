import { useEffect, useId, useRef, useState } from "react";
import type { MouseEvent, ReactNode } from "react";
import { Link, NavLink, matchPath, useLocation } from "react-router";
import { useT } from "@menuly/i18n";
import { LanguageSwitch, Logo, LogoutButton } from "@menuly/auth-ui";
import { Icon } from "./Icon";
import type { ShellRoute } from "./routes";
import { holds } from "./access";
import { useSession } from "./session";
import type { Session } from "./session";
import "./shell.css";

const RESTAURANT_PATH = "/r/:rid/*";

type Item = { to: string; route: ShellRoute };

// The routes the navigation lists for this session on this page.
function navigation(routes: ShellRoute[], session: Session, rid: string | undefined): Item[] {
  const items: Item[] = [];
  for (const route of routes) {
    if (route.navKey === undefined) continue;
    if (route.path.includes(":rid") && rid === undefined) continue;
    if (!holds(session, route, rid)) continue;
    items.push({ to: route.path.replace(":rid", rid ?? ""), route });
  }
  return items;
}

function Entries({ items, labelledBy }: { items: Item[]; labelledBy?: string }) {
  const t = useT();
  return (
    <ul className="shell-nav" aria-labelledby={labelledBy}>
      {items.map(({ to, route }) => (
        <li key={route.path}>
          <NavLink to={to} end>
            {route.icon ? <Icon name={route.icon} /> : null}
            {t(route.navKey as NonNullable<ShellRoute["navKey"]>)}
          </NavLink>
        </li>
      ))}
    </ul>
  );
}

// The frame of both dashboards: a dark sidebar beside the page. On a narrow screen the
// sidebar is a bar, whose Menu button opens the rest.
export function ShellLayout({ routes, children }: { routes: ShellRoute[]; children: ReactNode }) {
  const t = useT();
  const { session } = useSession();
  const { pathname } = useLocation();
  const rid = matchPath(RESTAURANT_PATH, pathname)?.params.rid;
  const current = session.memberships.find((m) => m.restaurant_id === rid);
  const items = navigation(routes, session, rid);
  const main = items.filter((i) => i.route.navGroup !== "more");
  const more = items.filter((i) => i.route.navGroup === "more");
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const drawer = useId();
  const moreLabel = useId();
  const restaurantsLabel = useId();

  const bare = routes.some((r) => r.bare && matchPath(r.path, pathname));

  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  useEffect(() => {
    if (!open) return;
    const escape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setOpen(false);
      button.current?.focus();
    };
    window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, [open]);
  // A choice closes the open menu; a click elsewhere in it (the language) leaves it.
  const chosen = (event: MouseEvent) => {
    if (open && (event.target as Element).closest("a")) close();
  };

  const skip = (
    <a className="shell-skip" href="#shell-main">
      {t("shell.skip")}
    </a>
  );
  const page = (
    <main id="shell-main" className="shell-main">
      {children}
    </main>
  );
  if (bare) {
    return (
      <div className="shell-page shell-bare">
        {skip}
        {page}
      </div>
    );
  }

  return (
    <div className="shell-page">
      {skip}
      <header className="shell-side" data-open={open || undefined}>
        <div className="shell-bar">
          <Link to="/" className="shell-brand" aria-label="Menuly">
            <Logo variant="reversed" decorative />
          </Link>
          <button
            type="button"
            ref={button}
            className="shell-menu"
            aria-expanded={open}
            aria-controls={drawer}
            onClick={() => setOpen(!open)}
          >
            <Icon name="bars" />
            {t("shell.menu")}
          </button>
        </div>
        <div id={drawer} className="shell-drawer" onClick={chosen}>
          {current ? (
            <p className="shell-restaurant">
              {t("shell.restaurant_label", { name: current.display_name })}
            </p>
          ) : null}
          {/* The start page is the picker: it lists them already. */}
          {session.memberships.length > 1 && pathname !== "/" ? (
            <div className="shell-switch">
              <p id={restaurantsLabel}>{t("shell.restaurants")}</p>
              <ul className="shell-nav" aria-labelledby={restaurantsLabel}>
                {session.memberships.map((m) => (
                  <li key={m.restaurant_id}>
                    <Link
                      to={`/r/${m.restaurant_id}`}
                      aria-current={m.restaurant_id === rid ? "true" : undefined}
                    >
                      {m.display_name}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          {items.length > 0 ? (
            <nav aria-label={t("shell.nav.label")}>
              <Entries items={main} />
              {more.length > 0 ? (
                <>
                  <p id={moreLabel} className="shell-group">
                    {t("shell.more")}
                  </p>
                  <Entries items={more} labelledBy={moreLabel} />
                </>
              ) : null}
            </nav>
          ) : null}
          <div className="shell-account">
            <Link to="/account">{t("shell.account.link")}</Link>
            <LanguageSwitch />
            <LogoutButton />
          </div>
        </div>
      </header>
      {page}
    </div>
  );
}
