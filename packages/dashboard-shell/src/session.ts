import { useAuth } from "@menuly/auth-ui";
import type { ApiClient, components } from "@menuly/api-client";

export type Session = components["schemas"]["Session"];

// The session of the signed-in user. The shell renders only behind AuthGate's
// signed-in state, so anything else is a programming error.
export function useSession(): { session: Session; client: ApiClient } {
  const { state, client } = useAuth();
  if (state.status !== "signed_in") throw new Error("the shell needs a signed-in session");
  return { session: state.session, client };
}

// Optional two-step verification (D-36): offered to a restaurant user without a factor
// in the restaurant dashboard. Internal users enrol at login (D-50).
export function useNeedsTwoStep(): boolean {
  const { app, state } = useAuth();
  return (
    app === "restaurant" &&
    state.status === "signed_in" &&
    state.session.user.kind === "restaurant" &&
    !state.session.totp_enrolled
  );
}
