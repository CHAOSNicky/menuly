import { Link, Navigate, useLocation } from "react-router";
import { useT } from "@menuly/i18n";
import { useSession } from "@menuly/dashboard-shell";

// The start page: the one restaurant of a user with a single membership, a picker for
// several, an empty state for none. After a restaurant closed on the user the page shows
// the notice and never opens a restaurant by itself, so a stale session cannot loop.
export function Start() {
  const t = useT();
  const { session } = useSession();
  const { state } = useLocation() as { state: { closed?: boolean } | null };
  const closed = state?.closed === true;
  const memberships = session.memberships;

  const [only] = memberships;
  if (!closed && memberships.length === 1 && only) {
    return <Navigate to={`/r/${only.restaurant_id}`} replace />;
  }
  const notice = closed ? (
    <p role="status" className="shell-notice">
      {t("restaurant.closed_notice")}
    </p>
  ) : null;

  if (memberships.length === 0) {
    return (
      <>
        <h1>{t("restaurant.empty.title")}</h1>
        {notice}
        <p>{t("restaurant.empty.body")}</p>
      </>
    );
  }
  return (
    <>
      <h1>{t("restaurant.picker.title")}</h1>
      {notice}
      <p>{t("restaurant.picker.help")}</p>
      <ul className="shell-list">
        {memberships.map((m) => (
          <li key={m.restaurant_id}>
            <Link to={`/r/${m.restaurant_id}`}>{m.display_name}</Link>
          </li>
        ))}
      </ul>
    </>
  );
}
