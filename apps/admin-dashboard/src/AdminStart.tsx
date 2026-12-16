import { Navigate } from "react-router";
import { Home, useSession } from "@menuly/dashboard-shell";

// A user who sees restaurants starts on the list; a Photographer has none and keeps the
// shared start page.
export function AdminStart() {
  const { session } = useSession();
  if (session.internal_capabilities.includes("restaurants.access_all")) {
    return <Navigate to="/restaurants" replace />;
  }
  return <Home />;
}
