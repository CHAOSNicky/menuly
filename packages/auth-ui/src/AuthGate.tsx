import { useCallback, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";
import { useLocale, useT } from "@menuly/i18n";
import type { ApiClient } from "@menuly/api-client";
import { AuthContext } from "./context";
import type { AuthApp, SessionState } from "./context";
import { AuthLayout } from "./AuthLayout";
import { InvitationAcceptScreen } from "./InvitationAcceptScreen";
import { LoginScreen } from "./LoginScreen";
import { LogoutButton } from "./LogoutButton";
import { ResetRoute } from "./ResetRoute";
import { TOTPEnrolScreen } from "./TOTPEnrolScreen";
import { TOTPVerifyScreen } from "./TOTPVerifyScreen";
import { AUTH_PATHS, returnPathOf, safeReturnPath } from "./returnPath";
import type { ReturnState } from "./returnPath";
import { clearLocaleChosen, storeLocale } from "./strings";

// Where a visitor in this state belongs on an auth path, or null when the path is theirs.
function redirectFor(path: string, state: SessionState, app: AuthApp): string | null {
  const pending = state.status === "pending" ? state : null;
  const signedIn = state.status === "signed_in";
  const pendingHome = pending?.mfa === "enrolment_required" ? "/totp/enrol" : "/totp";
  switch (path) {
    case "/reset":
    case "/invite":
      return null;
    case "/login":
      return signedIn ? "/" : pending ? pendingHome : null;
    case "/totp":
      return signedIn
        ? "/"
        : pending
          ? pending.mfa === "required"
            ? null
            : "/totp/enrol"
          : "/login";
    case "/totp/enrol":
      // Restaurant users enrol from a complete session (optional, D-36).
      if (signedIn) return app === "restaurant" ? null : "/";
      return pending ? (pending.mfa === "enrolment_required" ? null : "/totp") : "/login";
    default:
      return signedIn ? null : pending ? pendingHome : "/login";
  }
}

async function readSession(client: ApiClient): Promise<SessionState> {
  try {
    const { data, response, error } = await client.GET("/api/auth/session");
    if (data) {
      return "user" in data
        ? { status: "signed_in", session: data }
        : { status: "pending", mfa: data.mfa };
    }
    if (response.status === 401) return { status: "anonymous" };
    if (error?.code === "restaurant_access_closed") return { status: "closed" };
    return { status: "error" };
  } catch {
    return { status: "error" };
  }
}

export function AuthGate({
  app,
  client,
  children,
}: {
  app: AuthApp;
  client: ApiClient;
  children: ReactNode;
}) {
  const t = useT();
  const { setLocale } = useLocale();
  const location = useLocation();
  const { pathname } = location;
  const [state, setState] = useState<SessionState>({ status: "loading" });

  const refresh = useCallback(async () => setState(await readSession(client)), [client]);

  useEffect(() => {
    let current = true;
    void readSession(client).then((next) => {
      if (current) setState(next);
    });
    return () => {
      current = false;
    };
  }, [client]);

  // The user's stored language wins over the one chosen before login, and uses up a
  // choice still waiting from before. The invitation page keeps the language of its
  // link: it may be for someone else than whoever is signed in (doc 03 §13).
  const stored = state.status === "signed_in" ? state.session.user.ui_locale : null;
  const onInvitation = pathname === "/invite";
  useEffect(() => {
    if (!stored) return;
    clearLocaleChosen();
    if (onInvitation) return;
    setLocale(stored);
    storeLocale(stored);
  }, [stored, onInvitation, setLocale]);

  // A visitor who loses a session (logout) is not sent back to the page they left: only
  // a visitor who asked for a page without a session has it kept for after login. The
  // location where the session ended is remembered; the redirect moves away from it.
  const [lastStatus, setLastStatus] = useState(state.status);
  const [endedAt, setEndedAt] = useState<string | null>(null);
  if (state.status !== lastStatus) {
    setLastStatus(state.status);
    // Any way into "anonymous" except the first read: logout, the closed screen, an error.
    if (state.status === "anonymous" && lastStatus !== "loading") setEndedAt(location.key);
  }
  const lostSession = endedAt === location.key;

  const value = useMemo(() => ({ app, client, state, refresh }), [app, client, state, refresh]);

  // /reset and /invite need no session: they work while the session read fails or
  // access is closed.
  const needsNoSession = pathname === "/reset" || pathname === "/invite";

  let content: ReactNode;
  if (state.status === "loading") {
    content = (
      <AuthLayout title={t("common.loading")}>
        <p role="status">{t("common.loading")}</p>
      </AuthLayout>
    );
  } else if (state.status === "error" && !needsNoSession) {
    content = (
      <AuthLayout title={t("auth.error.generic")}>
        <button type="button" className="auth-primary" onClick={() => void refresh()}>
          {t("common.retry")}
        </button>
      </AuthLayout>
    );
  } else if (state.status === "closed" && !needsNoSession) {
    content = (
      <AuthLayout title={t("auth.login.title")}>
        <p role="alert" className="auth-error">
          {t("auth.error.access_closed")}
        </p>
        <LogoutButton />
      </AuthLayout>
    );
  } else {
    const target = redirectFor(pathname, state, app);
    if (target !== null) {
      // The page asked for travels in router state, through the login and code steps,
      // and is checked again when it is used.
      const asked = AUTH_PATHS.has(pathname)
        ? returnPathOf(location.state)
        : safeReturnPath(`${pathname}${location.search}${location.hash}`);
      if (target === "/") {
        content = <Navigate to={returnPathOf(location.state) ?? "/"} replace />;
      } else {
        const carried: ReturnState | undefined =
          asked !== null && !lostSession ? { returnTo: asked } : undefined;
        content = <Navigate to={target} replace state={carried} />;
      }
    } else {
      switch (pathname) {
        case "/login":
          content = <LoginScreen />;
          break;
        case "/totp":
          content = <TOTPVerifyScreen />;
          break;
        case "/totp/enrol":
          content = <TOTPEnrolScreen />;
          break;
        case "/reset":
          content = <ResetRoute />;
          break;
        case "/invite":
          content = <InvitationAcceptScreen />;
          break;
        default:
          content = children;
      }
    }
  }
  return <AuthContext.Provider value={value}>{content}</AuthContext.Provider>;
}
