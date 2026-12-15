import { createContext, useContext } from "react";
import type { ApiClient, components } from "@menuly/api-client";

export type AuthApp = "restaurant" | "admin";
type Session = components["schemas"]["Session"];

export type SessionState =
  | { status: "loading" }
  | { status: "error" }
  | { status: "closed" }
  | { status: "anonymous" }
  | { status: "pending"; mfa: "required" | "enrolment_required" }
  | { status: "signed_in"; session: Session };

export interface AuthContextValue {
  app: AuthApp;
  client: ApiClient;
  state: SessionState;
  // Reads the session again; the gate then moves the visitor to the right page.
  refresh: () => Promise<void>;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("AuthGate is missing");
  return value;
}
