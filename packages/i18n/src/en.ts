// English UI strings (D-28). Keys are the contract: kn.ts must define every key.
// Placeholders are written {name} and filled by useT's second argument.
export const en = {
  "language.label": "Language",
  "language.name.en": "English",
  "language.name.kn": "Kannada",
  "language.switch_to": "Switch language to {language}",
  "language.save_failed": "Your language choice could not be saved.",

  "common.loading": "Loading…",
  "common.retry": "Try again",
  "common.continue": "Continue",
  "common.back_to_login": "Back to log in",

  "auth.error.generic": "Something went wrong. Try again.",
  "auth.error.throttled": "Too many attempts. Wait 15 minutes, then try again.",
  "auth.error.busy": "Many people are signing in right now. Try again in a few seconds.",
  "auth.error.access_closed":
    "Dashboard access for your restaurant is closed. Contact Menuly support.",
  "auth.error.password_length": "Use 10 to 128 characters.",
  "auth.token.invalid": "This link is not valid or has expired.",

  "auth.email.label": "Email",
  "auth.password.label": "Password",
  "auth.password.new_label": "New password",
  "auth.password.hint": "10 to 128 characters.",
  "auth.logout": "Log out",

  "auth.login.title": "Log in",
  "auth.login.submit": "Log in",
  "auth.login.error": "Email or password is not correct.",
  "auth.login.forgot": "Forgot your password?",

  "auth.totp.verify_title": "Two-step verification",
  "auth.totp.verify_intro": "Enter the 6-digit code from your authenticator app.",
  "auth.totp.code_label": "Authentication code",
  "auth.totp.recovery_label": "Recovery code",
  "auth.totp.verify_submit": "Verify",
  "auth.totp.use_recovery": "Use a recovery code instead",
  "auth.totp.use_app": "Use the authenticator app instead",
  "auth.totp.error_invalid": "That code is not correct or was already used.",

  "auth.enrol.title": "Set up two-step verification",
  "auth.enrol.password_intro": "Enter your password to start.",
  "auth.enrol.preparing": "Preparing your key…",
  "auth.enrol.scan": "Scan this QR code with your authenticator app.",
  "auth.enrol.qr_alt": "QR code for your authenticator app",
  "auth.enrol.secret_intro": "Or enter this key by hand:",
  "auth.enrol.confirm_label": "Code from the app",
  "auth.enrol.confirm_submit": "Confirm and turn on",
  "auth.enrol.already": "Two-step verification is already on for your account.",

  "auth.recovery.title": "Your recovery codes",
  "auth.recovery.intro":
    "If you lose your authenticator app, each of these codes works once. They are shown only now. Store them somewhere safe.",
  "auth.recovery.stored": "I have stored them",

  "auth.reset_request.title": "Reset your password",
  "auth.reset_request.intro": "Enter your email. If an account exists, we send a link.",
  "auth.reset_request.submit": "Send reset link",
  "auth.reset_request.sent":
    "If an account exists for that email, a reset link is on its way. It works for 60 minutes.",
  "auth.reset_complete.title": "Choose a new password",
  "auth.reset_complete.submit": "Set password",
  "auth.reset_complete.done": "Your password is set. Log in with it.",
  "auth.reset_complete.request_new": "Ask for a new link",

  "auth.invite.title": "Accept your invitation",
  "auth.invite.name_label": "Your name (optional)",
  "auth.invite.existing": "I already have a Menuly account",
  "auth.invite.password_needed": "Choose a password for your new account.",
  "auth.invite.submit": "Accept invitation",
  "auth.invite.done_new": "Your account is ready. Log in to continue.",
  "auth.invite.done_existing": "Invitation accepted. Log in with your existing password.",

  "home.restaurant.title": "Restaurant dashboard",
  "home.admin.title": "Admin dashboard",
  "home.signed_in_as": "Signed in as {name}",
} as const;
