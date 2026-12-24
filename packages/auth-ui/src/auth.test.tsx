import { useLocation } from "react-router";
import { cleanup, configure, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AuthGate } from "./AuthGate";
import { AuthContext } from "./context";
import { RecoveryCodesScreen } from "./RecoveryCodesScreen";
import { LanguageSwitch } from "./LanguageSwitch";
import { LogoutButton } from "./LogoutButton";
import { problem, pending, renderAt, scripted, signedIn, user } from "./testing";

configure({ asyncUtilTimeout: 4000 });

const unauthenticated = problem(401, "unauthenticated");
const home = <p>home placeholder</p>;

// Shows where the router is, so a test can see which page a visitor landed on.
function Where() {
  const { pathname, search, hash } = useLocation();
  return (
    <>
      <p>{`at ${pathname}${search}${hash}`}</p>
      <LogoutButton />
    </>
  );
}

function type(label: string | RegExp, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
});
afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

describe("login", () => {
  it("shows one generic message for every failed login", async () => {
    for (const reply of [
      problem(401, "invalid_credentials"),
      problem(403, "forbidden_capability"),
    ]) {
      const { client } = scripted({
        "GET /api/auth/session": unauthenticated,
        "POST /api/auth/login": reply,
      });
      const view = renderAt(
        <AuthGate app="restaurant" client={client}>
          {home}
        </AuthGate>,
        "/login",
      );
      await screen.findByRole("heading", { name: "Log in" });
      type("Email", "owner@example.test");
      type("Password", "CHANGE_ME_password");
      fireEvent.click(screen.getByRole("button", { name: "Log in" }));
      const alert = await screen.findByRole("alert");
      expect(alert.textContent).toBe("Email or password is not correct.");
      view.unmount();
    }
  });

  it("shows the paused notice when the restaurant's dashboard access is closed", async () => {
    const { client } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/login": problem(403, "restaurant_access_closed"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/login",
    );
    await screen.findByRole("heading", { name: "Log in" });
    type("Email", "owner@example.test");
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Log in" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Dashboard access for your restaurant is closed. Contact Menuly support.",
    );
  });

  it("shows the throttled message", async () => {
    const { client } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/login": problem(429, "throttled"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/login",
    );
    await screen.findByRole("heading", { name: "Log in" });
    type("Email", "owner@example.test");
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Log in" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Too many attempts. Wait 15 minutes, then try again.",
    );
  });

  it("sends the language chosen before login and goes to the second factor", async () => {
    localStorage.setItem("menuly.ui_locale", "kn");
    localStorage.setItem("menuly.ui_locale_chosen", "1");
    let sessions = 0;
    const { client, seen } = scripted({
      "GET /api/auth/session": () => (sessions++ === 0 ? unauthenticated : pending("required")),
      "POST /api/auth/login": {
        body: {
          user: { ...user, ui_locale: "en" },
          mfa: "required",
          csrf_token: "CHANGE_ME_token",
        },
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/login",
    );
    await screen.findByRole("heading", { name: "Log in" });
    type("Email", "owner@example.test");
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Log in" }));
    await screen.findByRole("heading", { name: "Two-step verification" });
    const login = seen.find((s) => s.path === "/api/auth/login");
    expect(login?.body).toEqual({
      email: "owner@example.test",
      password: "CHANGE_ME_password",
      ui_locale: "kn",
    });
    expect(login?.csrf).toBe("1");
    // Once sent, the choice is used up: the next person's login does not carry it.
    expect(localStorage.getItem("menuly.ui_locale_chosen")).toBeNull();
  });

  // Two people on one browser: the second must keep the language of their own account.
  it("a login sends the language only when the person chose it since the last login", async () => {
    let account = "ta";
    let inside = false;
    const { client, seen } = scripted({
      "GET /api/auth/session": () =>
        inside
          ? { body: { ...(signedIn.body as object), user: { ...user, ui_locale: account } } }
          : unauthenticated,
      "POST /api/auth/login": () => {
        inside = true;
        return {
          body: {
            user: { ...user, ui_locale: account },
            mfa: "none",
            csrf_token: "CHANGE_ME_token",
          },
        };
      },
      "POST /api/auth/logout": () => {
        inside = false;
        return { status: 204 };
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <Where />
      </AuthGate>,
      "/login",
    );
    const logIn = async (title: string, email: string, password: string, submit: string) => {
      await screen.findByRole("heading", { name: title });
      type(email, "owner@example.test");
      type(password, "CHANGE_ME_password");
      fireEvent.click(screen.getByRole("button", { name: submit }));
    };
    await logIn("Log in", "Email", "Password", "Log in");
    await screen.findByText("at /");
    fireEvent.click(screen.getByRole("button", { name: "வெளியேறு" }));
    account = "kn";
    await logIn("உள்நுழைவு", "மின்னஞ்சல்", "கடவுச்சொல்", "உள்நுழை");
    await waitFor(() => expect(document.documentElement.lang).toBe("kn"));
    const logins = seen.filter((s) => s.path === "/api/auth/login");
    expect(logins).toHaveLength(2);
    expect(logins[1]?.body).not.toHaveProperty("ui_locale");
  });

  it("ignores a stored language it does not know", async () => {
    localStorage.setItem("menuly.ui_locale", "fr");
    localStorage.setItem("menuly.ui_locale_chosen", "1");
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/login": problem(401, "invalid_credentials"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/login",
    );
    await screen.findByRole("heading", { name: "Log in" });
    type("Email", "owner@example.test");
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Log in" }));
    await screen.findByRole("alert");
    expect(seen.find((s) => s.path === "/api/auth/login")?.body).not.toHaveProperty("ui_locale");
  });
});

describe("second factor", () => {
  // Picked between the password and the code, after the login took its choice: it must
  // not wait for the next person who logs in on this browser.
  it("a language picked at the code step does not reach the next login", async () => {
    let verified = false;
    const { client } = scripted({
      "GET /api/auth/session": () => (verified ? signedIn : pending("required")),
      "POST /api/auth/totp/verify": () => {
        verified = true;
        return { body: { csrf_token: "CHANGE_ME_token_2" } };
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/totp",
    );
    await screen.findByRole("heading", { name: "Two-step verification" });
    fireEvent.change(screen.getByRole("combobox", { name: "Language" }), {
      target: { value: "kn" },
    });
    fireEvent.click(screen.getByRole("button", { name: "ಬದಲಿಗೆ ರಿಕವರಿ ಕೋಡ್ ಬಳಸಿ" }));
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "abcd-efgh-jkmn" } });
    fireEvent.click(screen.getByRole("button", { name: "ಪರಿಶೀಲಿಸಿ" }));
    await screen.findByText("home placeholder");
    await waitFor(() => expect(localStorage.getItem("menuly.ui_locale_chosen")).toBeNull());
  });

  it("verifies a TOTP code, or a recovery code, and opens the home page", async () => {
    let verified = false;
    const { client, seen } = scripted({
      "GET /api/auth/session": () => (verified ? signedIn : pending("required")),
      "POST /api/auth/totp/verify": () => {
        verified = true;
        return { body: { csrf_token: "CHANGE_ME_token_2" } };
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/totp",
    );
    await screen.findByRole("heading", { name: "Two-step verification" });
    fireEvent.click(screen.getByRole("button", { name: "Use a recovery code instead" }));
    type("Recovery code", "abcd-efgh-jkmn");
    fireEvent.click(screen.getByRole("button", { name: "Verify" }));
    await screen.findByText("home placeholder");
    expect(seen.find((s) => s.path === "/api/auth/totp/verify")?.body).toEqual({
      recovery_code: "abcd-efgh-jkmn",
    });
  });

  it("shows a wrong code as an error", async () => {
    const { client } = scripted({
      "GET /api/auth/session": pending("required"),
      "POST /api/auth/totp/verify": problem(401, "invalid_code"),
    });
    renderAt(
      <AuthGate app="admin" client={client}>
        {home}
      </AuthGate>,
      "/totp",
    );
    await screen.findByRole("heading", { name: "Two-step verification" });
    type("Authentication code", "123456");
    fireEvent.click(screen.getByRole("button", { name: "Verify" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "That code is not correct or was already used.",
    );
  });

  it("sends a pending session without a factor to enrolment", async () => {
    const { client } = scripted({
      "GET /api/auth/session": pending("enrolment_required"),
      "POST /api/auth/totp/enrolment": {
        body: { secret_base32: "AAAA", otpauth_uri: "otpauth://x", qr_svg: "<svg/>" },
      },
    });
    renderAt(
      <AuthGate app="admin" client={client}>
        {home}
      </AuthGate>,
      "/",
    );
    await screen.findByRole("heading", { name: "Set up two-step verification" });
  });
});

describe("enrolment", () => {
  const enrolment = {
    body: {
      secret_base32: "JBSWY3DPEHPK3PXP",
      otpauth_uri: "otpauth://totp/Menuly:owner@example.test?secret=JBSWY3DPEHPK3PXP",
      qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>',
    },
  };
  const codes = Array.from({ length: 10 }, (_, i) => `abcd-efgh-jkm${i}`);

  it("admin: shows the QR and the secret, needs a confirmed code, then shows recovery codes once", async () => {
    let confirmed = false;
    const { client, seen } = scripted({
      "GET /api/auth/session": () => (confirmed ? signedIn : pending("enrolment_required")),
      "POST /api/auth/totp/enrolment": enrolment,
      "POST /api/auth/totp/enrolment/confirm": () => {
        confirmed = true;
        return { body: { recovery_codes: codes, csrf_token: "CHANGE_ME_token_2" } };
      },
    });
    renderAt(
      <AuthGate app="admin" client={client}>
        {home}
      </AuthGate>,
      "/totp/enrol",
    );
    const qr = await screen.findByAltText("QR code for your authenticator app");
    expect(qr.getAttribute("src")).toMatch(/^data:image\/svg\+xml/);
    expect(screen.getByText("JBSWY3DPEHPK3PXP")).toBeDefined();
    // The admin enrolment sends no password and starts once.
    const starts = seen.filter((s) => s.path === "/api/auth/totp/enrolment");
    expect(starts).toHaveLength(1);
    expect(starts[0]?.body).toBeUndefined();

    // An empty code is not sent.
    fireEvent.click(screen.getByRole("button", { name: "Confirm and turn on" }));
    expect(seen.some((s) => s.path.endsWith("/confirm"))).toBe(false);

    type("Code from the app", "123456");
    fireEvent.click(screen.getByRole("button", { name: "Confirm and turn on" }));
    await screen.findByRole("heading", { name: "Your recovery codes" });
    expect(screen.getAllByRole("listitem")).toHaveLength(10);
    const next = screen.getByRole("button", { name: "Continue" }) as HTMLButtonElement;
    expect(next.disabled).toBe(true);
    fireEvent.click(screen.getByLabelText("I have stored them"));
    expect(next.disabled).toBe(false);
    fireEvent.click(next);
    await screen.findByText("home placeholder");
  });

  it("restaurant: sends the current password to start", async () => {
    const { client, seen } = scripted({
      "GET /api/auth/session": signedIn,
      "POST /api/auth/totp/enrolment": enrolment,
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/totp/enrol",
    );
    await screen.findByLabelText("Password");
    expect(seen.some((s) => s.path === "/api/auth/totp/enrolment")).toBe(false);
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    await screen.findByAltText("QR code for your authenticator app");
    expect(seen.find((s) => s.path === "/api/auth/totp/enrolment")?.body).toEqual({
      current_password: "CHANGE_ME_password",
    });
  });

  it("recovery codes screen asks to confirm before continuing", () => {
    let stored = 0;
    const { client } = scripted({});
    renderAt(
      <AuthContext.Provider
        value={{ app: "admin", client, state: { status: "anonymous" }, refresh: async () => {} }}
      >
        <RecoveryCodesScreen codes={["abcd-efgh-jkmn"]} onStored={() => void stored++} />
      </AuthContext.Provider>,
      "/",
    );
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(stored).toBe(0);
    fireEvent.click(screen.getByLabelText("I have stored them"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(stored).toBe(1);
  });
});

describe("password reset", () => {
  it("request: gives the same answer whatever the account", async () => {
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/password-reset": { status: 202 },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/reset",
    );
    await screen.findByRole("heading", { name: "Reset your password" });
    type("Email", "nobody@example.test");
    fireEvent.click(screen.getByRole("button", { name: "Send reset link" }));
    await screen.findByText(/a reset link is on its way/);
    expect(seen.find((s) => s.path === "/api/auth/password-reset")?.body).toEqual({
      email: "nobody@example.test",
    });
  });

  it("complete: enforces 10 to 128 characters before sending, and clears the token from the URL", async () => {
    window.history.replaceState(null, "", "/reset#token=CHANGE_ME_reset_token");
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/password-reset/complete": { status: 204 },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/reset",
    );
    await screen.findByRole("heading", { name: "Choose a new password" });
    // The token is removed from the address bar before any request.
    expect(window.location.hash).toBe("");
    type("New password", "short");
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Use 10 to 128 characters.");
    expect(seen.some((s) => s.path.endsWith("/complete"))).toBe(false);
    type("New password", "x".repeat(129));
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    await waitFor(() =>
      expect(
        (screen.getByRole("button", { name: "Set password" }) as HTMLButtonElement).disabled,
      ).toBe(false),
    );
    expect(seen.some((s) => s.path.endsWith("/complete"))).toBe(false);

    type("New password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    await screen.findByText("Your password is set. Log in with it.");
    expect(seen.find((s) => s.path.endsWith("/complete"))?.body).toEqual({
      token: "CHANGE_ME_reset_token",
      password: "CHANGE_ME_long_password",
    });
  });

  it("complete: an invalid link offers a new one", async () => {
    window.history.replaceState(null, "", "/reset#token=CHANGE_ME_old");
    const { client } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/password-reset/complete": problem(400, "invalid_token"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/reset",
    );
    await screen.findByRole("heading", { name: "Choose a new password" });
    type("New password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "This link is not valid or has expired.",
    );
  });
});

describe("invitation", () => {
  it("asks for a password only for a new user, and posts the token and language", async () => {
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_invite");
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": { body: { existing_account: false } },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/invite",
    );
    await screen.findByRole("heading", { name: "Accept your invitation" });
    expect(window.location.hash).toBe("");
    expect(screen.getByLabelText("Password")).toBeDefined();
    fireEvent.click(screen.getByLabelText("I already have a Menuly account"));
    expect(screen.queryByLabelText("Password")).toBeNull();
    fireEvent.click(screen.getByLabelText("I already have a Menuly account"));

    // A new user needs a password of 10 to 128 characters.
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Use 10 to 128 characters.");
    expect(seen.some((s) => s.path.endsWith("/accept"))).toBe(false);

    type("Password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    await screen.findByText("Your account is ready. Log in to continue.");
    expect(seen.find((s) => s.path.endsWith("/accept"))?.body).toEqual({
      token: "CHANGE_ME_invite",
      password: "CHANGE_ME_long_password",
      ui_locale: "en",
    });
  });

  it("an existing account sends no password", async () => {
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_invite");
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": { body: { existing_account: true } },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/invite",
    );
    await screen.findByRole("heading", { name: "Accept your invitation" });
    fireEvent.click(screen.getByLabelText("I already have a Menuly account"));
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    await screen.findByText("Invitation accepted. Log in with your existing password.");
    expect(seen.find((s) => s.path.endsWith("/accept"))?.body).toEqual({
      token: "CHANGE_ME_invite",
      ui_locale: "en",
    });
  });
});

describe("invitation, the language of the link", () => {
  function open(fragment: string) {
    window.history.replaceState(null, "", `/invite#token=CHANGE_ME_invite${fragment}`);
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": { body: { existing_account: true } },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/invite",
    );
    return seen;
  }

  it("the invitation page opens in the language of the link", async () => {
    // Someone else chose a language on this browser and did not log in.
    localStorage.setItem("menuly.ui_locale", "kn");
    localStorage.setItem("menuly.ui_locale_chosen", "1");
    const seen = open("&lang=ta");
    await screen.findByRole("heading", { name: "உங்கள் அழைப்பை ஏற்கவும்" });
    expect(window.location.hash).toBe("");
    expect(localStorage.getItem("menuly.ui_locale")).toBe("ta");
    // The link's language is nobody's choice: the next login does not send it.
    expect(localStorage.getItem("menuly.ui_locale_chosen")).toBeNull();
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "அழைப்பை ஏற்றுக்கொள்" }));
    await waitFor(() =>
      expect(seen.find((s) => s.path.endsWith("/accept"))?.body).toEqual({
        token: "CHANGE_ME_invite",
        ui_locale: "ta",
      }),
    );
  });

  // A colleague is signed in on this browser: the invitee still reads, and keeps,
  // the language of their own invitation.
  it("keeps the link's language while someone else is signed in", async () => {
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_invite&lang=ta");
    const { client, seen } = scripted({
      "GET /api/auth/session": signedIn,
      "POST /api/auth/invitations/accept": { body: { existing_account: false } },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/invite",
    );
    await screen.findByRole("heading", { name: "உங்கள் அழைப்பை ஏற்கவும்" });
    fireEvent.change(screen.getByLabelText("கடவுச்சொல்"), {
      target: { value: "CHANGE_ME_long_password" },
    });
    fireEvent.click(screen.getByRole("button", { name: "அழைப்பை ஏற்றுக்கொள்" }));
    await waitFor(() =>
      expect(seen.find((s) => s.path.endsWith("/accept"))?.body).toMatchObject({
        ui_locale: "ta",
      }),
    );
  });

  it("ignores a language it does not know", async () => {
    localStorage.setItem("menuly.ui_locale", "kn");
    open("&lang=fr");
    await screen.findByRole("heading", { name: "Accept your invitation" });
    expect(window.location.hash).toBe("");
    expect(localStorage.getItem("menuly.ui_locale")).toBe("kn");
  });
});

describe("invitation, existing account ticked by mistake", () => {
  it("unticks the box and asks for a password when the API says a new user needs one", async () => {
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_invite");
    const { client } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": problem(400, "invalid_request"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/invite",
    );
    await screen.findByRole("heading", { name: "Accept your invitation" });
    fireEvent.click(screen.getByLabelText("I already have a Menuly account"));
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Choose a password for your new account.",
    );
    expect(screen.getByLabelText("Password")).toBeDefined();
    expect(
      (screen.getByLabelText("I already have a Menuly account") as HTMLInputElement).checked,
    ).toBe(false);
  });
});

describe("logout from the closed screen", () => {
  it("sends the session token that the closed answer carried", async () => {
    const { client, seen } = scripted({
      "GET /api/auth/session": {
        ...problem(403, "restaurant_access_closed"),
        body: {
          type: "about:blank",
          title: "Forbidden",
          status: 403,
          code: "restaurant_access_closed",
          csrf_token: "CHANGE_ME_real_token",
        },
      },
      "POST /api/auth/logout": { status: 204 },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/",
    );
    await screen.findByRole("alert");
    fireEvent.click(screen.getByRole("button", { name: "Log out" }));
    await waitFor(() => expect(seen.some((s) => s.path === "/api/auth/logout")).toBe(true));
    expect(seen.find((s) => s.path === "/api/auth/logout")?.csrf).toBe("CHANGE_ME_real_token");
  });
});

describe("language switch", () => {
  const choose = (locale: string, label = "Language") =>
    fireEvent.change(screen.getByRole("combobox", { name: label }), { target: { value: locale } });

  it("lists the four languages in their own script and marks the current one", async () => {
    const { client } = scripted({ "GET /api/auth/session": unauthenticated });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/login",
      "hi",
    );
    const select = (await screen.findByRole("combobox", { name: "भाषा" })) as HTMLSelectElement;
    expect([...select.options].map((o) => [o.value, o.textContent, o.lang])).toEqual([
      ["en", "English", "en"],
      ["kn", "ಕನ್ನಡ", "kn"],
      ["hi", "हिन्दी", "hi"],
      ["ta", "தமிழ்", "ta"],
    ]);
    expect(select.value).toBe("hi");
  });

  it("choosing Tamil changes the screen, this browser and the account", async () => {
    const { client, seen } = scripted({
      "GET /api/auth/session": signedIn,
      "PUT /api/auth/me/ui-locale": { status: 204 },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <LanguageSwitch />
        <p>home placeholder</p>
      </AuthGate>,
      "/",
    );
    await screen.findByText("home placeholder");
    choose("ta");
    await waitFor(() => expect(document.documentElement.lang).toBe("ta"));
    expect(screen.getByRole("combobox", { name: "மொழி" })).toBeDefined();
    expect(localStorage.getItem("menuly.ui_locale")).toBe("ta");
    expect(seen.find((s) => s.method === "PUT")?.body).toEqual({ ui_locale: "ta" });
  });

  it("keeps the language and says so when it cannot be saved", async () => {
    const { client } = scripted({
      "GET /api/auth/session": signedIn,
      "PUT /api/auth/me/ui-locale": problem(500, "internal"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <LanguageSwitch />
        <p>home placeholder</p>
      </AuthGate>,
      "/",
    );
    await screen.findByText("home placeholder");
    choose("kn");
    expect((await screen.findByRole("alert")).textContent).toBe(
      "ನಿಮ್ಮ ಭಾಷೆಯ ಆಯ್ಕೆಯನ್ನು ಉಳಿಸಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
    );
    expect(document.documentElement.lang).toBe("kn");
  });

  it("stores the language, calls PUT /api/auth/me/ui-locale and renders in Kannada", async () => {
    const { client, seen } = scripted({
      "GET /api/auth/session": signedIn,
      "PUT /api/auth/me/ui-locale": { status: 204 },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        <LanguageSwitch />
        <p>home placeholder</p>
      </AuthGate>,
      "/",
    );
    await screen.findByText("home placeholder");
    choose("kn");
    await waitFor(() => expect(document.documentElement.lang).toBe("kn"));
    const put = seen.find((s) => s.path === "/api/auth/me/ui-locale");
    expect(put?.method).toBe("PUT");
    expect(put?.body).toEqual({ ui_locale: "kn" });
    expect(localStorage.getItem("menuly.ui_locale")).toBe("kn");
    // The account has it: nothing is left over for the next person's login.
    expect(localStorage.getItem("menuly.ui_locale_chosen")).toBeNull();
    expect(screen.getByRole("combobox", { name: "ಭಾಷೆ" })).toBeDefined();
  });

  it("before login it only stores the choice", async () => {
    const { client, seen } = scripted({ "GET /api/auth/session": unauthenticated });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/login",
    );
    await screen.findByRole("heading", { name: "Log in" });
    choose("kn");
    await screen.findByRole("heading", { name: "ಲಾಗಿನ್" });
    expect(seen.some((s) => s.method === "PUT")).toBe(false);
    expect(localStorage.getItem("menuly.ui_locale")).toBe("kn");
    expect(localStorage.getItem("menuly.ui_locale_chosen")).toBe("1");
  });

  it("the stored language of the user wins after login", async () => {
    const { client } = scripted({
      "GET /api/auth/session": {
        body: { ...(signedIn.body as object), user: { ...user, ui_locale: "kn" } },
      },
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/",
    );
    await screen.findByText("home placeholder");
    await waitFor(() => expect(document.documentElement.lang).toBe("kn"));
  });
});

describe("gate", () => {
  it("sends an anonymous visitor to the login page", async () => {
    const { client } = scripted({ "GET /api/auth/session": unauthenticated });
    renderAt(
      <AuthGate app="admin" client={client}>
        {home}
      </AuthGate>,
      "/",
    );
    await screen.findByRole("heading", { name: "Log in" });
  });

  it("explains a closed restaurant", async () => {
    const { client } = scripted({
      "GET /api/auth/session": problem(403, "restaurant_access_closed"),
    });
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      "/",
    );
    expect((await screen.findByRole("alert")).textContent).toContain("Dashboard access");
  });
});

describe("review fixes (batch C)", () => {
  const gate = (client: ReturnType<typeof scripted>["client"], path: string) =>
    renderAt(
      <AuthGate app="restaurant" client={client}>
        {home}
      </AuthGate>,
      path,
    );

  it("R3: after a dead reset link, 'Ask for a new link' shows the request screen", async () => {
    window.history.replaceState(null, "", "/reset#token=CHANGE_ME_old");
    const { client } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/password-reset/complete": problem(400, "invalid_token"),
    });
    gate(client, "/reset");
    await screen.findByRole("heading", { name: "Choose a new password" });
    type("New password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    await screen.findByText("This link is not valid or has expired.");
    fireEvent.click(screen.getByRole("link", { name: "Ask for a new link" }));
    await screen.findByRole("heading", { name: "Reset your password" });
  });

  it("a busy API (503) gets its own message on the login screen", async () => {
    const { client } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/login": problem(503, "busy"),
    });
    gate(client, "/login");
    await screen.findByRole("heading", { name: "Log in" });
    type("Email", "owner@example.test");
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Log in" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Many people are signing in right now. Try again in a few seconds.",
    );
  });

  it("a busy API (503) gets its own message on the reset and invitation screens", async () => {
    window.history.replaceState(null, "", "/reset#token=CHANGE_ME_t");
    const reset = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/password-reset/complete": problem(503, "busy"),
    });
    const view = gate(reset.client, "/reset");
    await screen.findByRole("heading", { name: "Choose a new password" });
    type("New password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Many people are signing in/);
    view.unmount();

    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_t");
    const invite = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": problem(503, "busy"),
    });
    gate(invite.client, "/invite");
    await screen.findByRole("heading", { name: "Accept your invitation" });
    type("Password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Many people are signing in/);
  });

  it("a busy API (503) gets its own message on the code screen", async () => {
    const { client } = scripted({
      "GET /api/auth/session": pending("required"),
      "POST /api/auth/totp/verify": problem(503, "busy"),
    });
    gate(client, "/totp");
    await screen.findByRole("heading", { name: "Two-step verification" });
    type("Authentication code", "123456");
    fireEvent.click(screen.getByRole("button", { name: "Verify" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Many people are signing in/);
  });

  it("t17-4: /reset and /invite stay usable when the session read fails", async () => {
    const { client } = scripted({ "GET /api/auth/session": { status: 500 } });
    const view = gate(client, "/reset");
    await screen.findByRole("heading", { name: "Reset your password" });
    view.unmount();
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_t");
    gate(client, "/invite");
    await screen.findByRole("heading", { name: "Accept your invitation" });
  });

  it("t17-4: /reset and /invite stay usable when access is closed", async () => {
    const { client } = scripted({
      "GET /api/auth/session": problem(403, "restaurant_access_closed"),
    });
    const view = gate(client, "/reset");
    await screen.findByRole("heading", { name: "Reset your password" });
    view.unmount();
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_t");
    gate(client, "/invite");
    await screen.findByRole("heading", { name: "Accept your invitation" });
  });

  it("t17-5: a network error on logout shows the generic message", async () => {
    const { client } = scripted({
      "GET /api/auth/session": problem(403, "restaurant_access_closed"),
      "POST /api/auth/logout": () => {
        throw new Error("network down");
      },
    });
    gate(client, "/");
    fireEvent.click(await screen.findByRole("button", { name: "Log out" }));
    await screen.findByText("Something went wrong. Try again.");
  });

  it("t17-6: a 422 shows the length message only when the problem names the password", async () => {
    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_t");
    const named = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": problem(422, "validation", { password: "length" }),
    });
    const view = gate(named.client, "/invite");
    await screen.findByRole("heading", { name: "Accept your invitation" });
    type("Password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Use 10 to 128 characters.");
    view.unmount();

    window.history.replaceState(null, "", "/invite#token=CHANGE_ME_t");
    const other = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": problem(422, "validation", { full_name: "length" }),
    });
    gate(other.client, "/invite");
    await screen.findByRole("heading", { name: "Accept your invitation" });
    type("Password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Something went wrong. Try again.");
  });

  it("R27: a hash-only navigation on /reset is read and removed from the address", async () => {
    window.history.replaceState(null, "", "/reset");
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/password-reset/complete": { status: 204 },
    });
    gate(client, "/reset");
    await screen.findByRole("heading", { name: "Reset your password" });
    window.history.pushState(null, "", "/reset#token=CHANGE_ME_new_link");
    window.dispatchEvent(new HashChangeEvent("hashchange"));
    await screen.findByRole("heading", { name: "Choose a new password" });
    expect(window.location.hash).toBe("");
    type("New password", "CHANGE_ME_long_password");
    fireEvent.click(screen.getByRole("button", { name: "Set password" }));
    await waitFor(() =>
      expect(seen.find((s) => s.path.endsWith("/complete"))?.body).toMatchObject({
        token: "CHANGE_ME_new_link",
      }),
    );
  });

  it("R27: a hash-only navigation on /invite is read and removed from the address", async () => {
    window.history.replaceState(null, "", "/invite");
    const { client, seen } = scripted({
      "GET /api/auth/session": unauthenticated,
      "POST /api/auth/invitations/accept": { body: { existing_account: true } },
    });
    gate(client, "/invite");
    await screen.findByRole("heading", { name: "Accept your invitation" });
    window.history.pushState(null, "", "/invite#token=CHANGE_ME_new_invite");
    window.dispatchEvent(new HashChangeEvent("hashchange"));
    await waitFor(() => expect(window.location.hash).toBe(""));
    fireEvent.click(screen.getByLabelText("I already have a Menuly account"));
    fireEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    await waitFor(() =>
      expect(seen.find((s) => s.path.endsWith("/accept"))?.body).toMatchObject({
        token: "CHANGE_ME_new_invite",
      }),
    );
  });
});

describe("return to the requested page after login", () => {
  const deep = "/r/00000000-0000-0000-0000-0000000000aa/reviews/42?tab=notes#reply";
  const loginReply = {
    body: { user, mfa: "none", csrf_token: "CHANGE_ME_token" },
  };

  function gate(app: "restaurant" | "admin", client: ReturnType<typeof scripted>["client"]) {
    return (
      <AuthGate app={app} client={client}>
        <Where />
      </AuthGate>
    );
  }

  function logIn() {
    type("Email", "owner@example.test");
    type("Password", "CHANGE_ME_password");
    fireEvent.click(screen.getByRole("button", { name: "Log in" }));
  }

  it("a signed-out visit to a deep path lands on that path after login", async () => {
    let signed = false;
    const { client, seen } = scripted({
      "GET /api/auth/session": () => (signed ? signedIn : unauthenticated),
      "POST /api/auth/login": () => {
        signed = true;
        return loginReply;
      },
    });
    renderAt(gate("restaurant", client), deep);
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByText(`at ${deep}`);
    // The path stays in the browser: no request carries it.
    for (const s of seen) {
      expect(s.search).toBe("");
      expect(JSON.stringify(s.body ?? null)).not.toContain("reviews");
    }
  });

  it("works the same at the admin app", async () => {
    let signed = false;
    const { client } = scripted({
      "GET /api/auth/session": () => (signed ? signedIn : unauthenticated),
      "POST /api/auth/login": () => {
        signed = true;
        return loginReply;
      },
    });
    renderAt(gate("admin", client), "/restaurants/abc/approvals");
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByText("at /restaurants/abc/approvals");
  });

  it("returns to the page after the second-factor step", async () => {
    let step: "anonymous" | "pending" | "signed" = "anonymous";
    const { client } = scripted({
      "GET /api/auth/session": () =>
        step === "signed" ? signedIn : step === "pending" ? pending("required") : unauthenticated,
      "POST /api/auth/login": () => {
        step = "pending";
        return { body: { user, mfa: "required", csrf_token: "CHANGE_ME_token" } };
      },
      "POST /api/auth/totp/verify": () => {
        step = "signed";
        return { body: { csrf_token: "CHANGE_ME_token_2" } };
      },
    });
    renderAt(gate("restaurant", client), deep);
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByRole("heading", { name: "Two-step verification" });
    type("Authentication code", "123456");
    fireEvent.click(screen.getByRole("button", { name: "Verify" }));
    await screen.findByText(`at ${deep}`);
  });

  it("returns to the page after enrolment that the app requires", async () => {
    let step: "anonymous" | "pending" | "signed" = "anonymous";
    const { client } = scripted({
      "GET /api/auth/session": () =>
        step === "signed"
          ? signedIn
          : step === "pending"
            ? pending("enrolment_required")
            : unauthenticated,
      "POST /api/auth/login": () => {
        step = "pending";
        return { body: { user, mfa: "enrolment_required", csrf_token: "CHANGE_ME_token" } };
      },
      "POST /api/auth/totp/enrolment": {
        body: { secret_base32: "AAAA", otpauth_uri: "otpauth://x", qr_svg: "<svg/>" },
      },
      "POST /api/auth/totp/enrolment/confirm": () => {
        step = "signed";
        return {
          body: {
            recovery_codes: Array.from({ length: 10 }, (_, i) => `abcd-efgh-jkm${i}`),
            csrf_token: "CHANGE_ME_token_2",
          },
        };
      },
    });
    renderAt(gate("admin", client), "/restaurants/abc/approvals?x=1");
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByAltText("QR code for your authenticator app");
    type("Code from the app", "123456");
    fireEvent.click(screen.getByRole("button", { name: "Confirm and turn on" }));
    await screen.findByRole("heading", { name: "Your recovery codes" });
    fireEvent.click(screen.getByLabelText("I have stored them"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    await screen.findByText("at /restaurants/abc/approvals?x=1");
  });

  it("a visit to the pending session's deep path returns there after verification", async () => {
    let verified = false;
    const { client } = scripted({
      "GET /api/auth/session": () => (verified ? signedIn : pending("required")),
      "POST /api/auth/totp/verify": () => {
        verified = true;
        return { body: { csrf_token: "CHANGE_ME_token_2" } };
      },
    });
    renderAt(gate("restaurant", client), deep);
    await screen.findByRole("heading", { name: "Two-step verification" });
    type("Authentication code", "123456");
    fireEvent.click(screen.getByRole("button", { name: "Verify" }));
    await screen.findByText(`at ${deep}`);
  });

  it.each([
    ["a protocol-relative address", "//evil.example"],
    ["a backslash address", "/\\evil.example"],
    ["an absolute address", "https://evil.example"],
    ["a doubled slash after a dot segment", "/.//evil.example"],
    ["a path with a control character", "/r/abc\u0000/reviews"],
    ["a path with a line break", "/r/abc\n/reviews"],
    ["a path with a backslash", "/r/a\\b"],
    ["a script address", "javascript:alert(1)"],
    ["a non-text value", 42],
  ])("falls back to the home page for %s", async (_name, returnTo) => {
    let signed = false;
    const { client } = scripted({
      "GET /api/auth/session": () => (signed ? signedIn : unauthenticated),
      "POST /api/auth/login": () => {
        signed = true;
        return loginReply;
      },
    });
    renderAt(gate("restaurant", client), { pathname: "/login", state: { returnTo } });
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByText("at /");
  });

  it("a plain visit to the login page lands on the home page", async () => {
    let signed = false;
    const { client } = scripted({
      "GET /api/auth/session": () => (signed ? signedIn : unauthenticated),
      "POST /api/auth/login": () => {
        signed = true;
        return loginReply;
      },
    });
    renderAt(gate("restaurant", client), "/login");
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByText("at /");
  });

  it.each([
    ["a doubled slash after a dot segment", "/.//evil.example"],
    ["a doubled slash after a parent segment", "/x/..//evil.example"],
    ["a doubled slash before the login path", "/.//login"],
    ["the login path after a dot segment", "/./login"],
    ["the login path with a slash", "/login/"],
  ])("a visit to %s keeps nothing and lands on the home page after login", async (_name, path) => {
    let signed = false;
    const { client } = scripted({
      "GET /api/auth/session": () => (signed ? signedIn : unauthenticated),
      "POST /api/auth/login": () => {
        signed = true;
        return loginReply;
      },
    });
    renderAt(gate("restaurant", client), path);
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByText("at /");
  });

  it("logout from the closed screen does not return to the page left", async () => {
    let step: "closed" | "anonymous" | "signed" = "closed";
    const { client } = scripted({
      "GET /api/auth/session": () =>
        step === "signed"
          ? signedIn
          : step === "closed"
            ? {
                ...problem(403, "restaurant_access_closed"),
                body: { code: "restaurant_access_closed", csrf_token: "CHANGE_ME_token" },
              }
            : unauthenticated,
      "POST /api/auth/logout": () => {
        step = "anonymous";
        return { status: 204 };
      },
      "POST /api/auth/login": () => {
        step = "signed";
        return loginReply;
      },
    });
    renderAt(gate("restaurant", client), deep);
    await screen.findByRole("alert");
    fireEvent.click(screen.getByRole("button", { name: "Log out" }));
    // The closed screen has the same title: wait for the form.
    await screen.findByLabelText("Email");
    logIn();
    await screen.findByText("at /");
  });

  it("logout keeps the old behaviour: the next login does not return to the page left", async () => {
    let signed = true;
    const { client } = scripted({
      "GET /api/auth/session": () => (signed ? signedIn : unauthenticated),
      "POST /api/auth/logout": () => {
        signed = false;
        return { status: 204 };
      },
      "POST /api/auth/login": () => {
        signed = true;
        return loginReply;
      },
    });
    renderAt(gate("restaurant", client), deep);
    await screen.findByText(`at ${deep}`);
    fireEvent.click(screen.getByRole("button", { name: "Log out" }));
    await screen.findByRole("heading", { name: "Log in" });
    logIn();
    await screen.findByText("at /");
  });
});
