import { Link, Route, Routes, useParams } from "react-router";
import { useT } from "@menuly/i18n";
import { AuthGate } from "@menuly/auth-ui";
import { createClient } from "@menuly/api-client";
import type { ApiClient } from "@menuly/api-client";
import { holds } from "./access";
import { AccountScreen } from "./AccountScreen";
import type { ShellRoute } from "./routes";
import { useSession } from "./session";
import { ShellLayout } from "./ShellLayout";

const defaultClient = createClient();

function NotFound() {
  const t = useT();
  return (
    <>
      <h1>{t("shell.not_found.title")}</h1>
      <p>
        <Link to="/">{t("shell.not_found.back")}</Link>
      </p>
    </>
  );
}

// A route with a capability opens only for a session that holds it: for a restaurant route
// the capability of the restaurant in the path. The server checks every request as well.
function Guarded({ route }: { route: ShellRoute }) {
  const t = useT();
  const { session } = useSession();
  const { rid } = useParams();
  if (holds(session, route, rid)) return <>{route.element}</>;
  return (
    <>
      <h1>{t("shell.forbidden.title")}</h1>
      <p>
        <Link to="/">{t("shell.not_found.back")}</Link>
      </p>
    </>
  );
}

// Router context and locale come from the caller (startDashboard, or a test).
export function DashboardApp({
  app,
  routes,
  client = defaultClient,
}: {
  app: "admin" | "restaurant";
  routes: ShellRoute[];
  client?: ApiClient;
}) {
  return (
    <AuthGate app={app} client={client}>
      <ShellLayout routes={routes}>
        <Routes>
          {routes.map((route) => (
            <Route key={route.path} path={route.path} element={<Guarded route={route} />} />
          ))}
          <Route path="/account" element={<AccountScreen />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </ShellLayout>
    </AuthGate>
  );
}
