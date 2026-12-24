import { useLayoutEffect, useState } from "react";
import { Link } from "react-router";
import { isUILocale, useLocale, useT } from "@menuly/i18n";
import { AuthLayout } from "./AuthLayout";
import { useAuth } from "./context";
import { Field } from "./Field";
import { FormError } from "./FormError";
import { clearLocaleChosen, errorKey, passwordLengthOk, storeLocale } from "./strings";
import { useAction } from "./useAction";
import { useHashLink } from "./useHashToken";

export function InvitationAcceptScreen() {
  const t = useT();
  const { locale, setLocale } = useLocale();
  const { client } = useAuth();
  const { token, lang } = useHashLink();
  const [existing, setExisting] = useState(false);
  const [fullName, setFullName] = useState("");
  const [password, setPassword] = useState("");
  const [done, setDone] = useState<"new" | "existing" | null>(null);
  const { busy, error, submit } = useAction(async () => {
    if (!existing && !passwordLengthOk(password)) return "auth.error.password_length";
    const name = fullName.trim();
    const {
      data,
      response,
      error: problem,
    } = await client.POST("/api/auth/invitations/accept", {
      body: {
        token,
        ...(existing ? {} : { password }),
        ...(name === "" ? {} : { full_name: name }),
        ui_locale: locale,
      },
    });
    if (data) {
      setDone(data.existing_account ? "existing" : "new");
      return null;
    }
    if (problem?.code === "invalid_token") return "auth.token.invalid";
    if (problem?.code === "invalid_request" && existing) {
      // A new user sent no password: show the field again.
      setExisting(false);
      return "auth.invite.password_needed";
    }
    // 422 names the invalid field; only the password has a message of its own.
    if (response.status === 422 && problem?.errors?.password !== undefined) {
      return "auth.error.password_length";
    }
    return errorKey(response.status, problem?.code);
  });

  // The invited person has no session yet: the page opens in the language of the email,
  // before it is painted. Nobody chose it here, so the next login does not send it.
  useLayoutEffect(() => {
    if (!isUILocale(lang)) return;
    setLocale(lang);
    storeLocale(lang);
    clearLocaleChosen();
  }, [lang, setLocale]);

  const loginLink = (
    <p>
      <Link to="/login">{t("common.back_to_login")}</Link>
    </p>
  );

  if (token === "" && done === null) {
    return (
      <AuthLayout title={t("auth.invite.title")}>
        <p role="alert" className="auth-error">
          {t("auth.token.invalid")}
        </p>
        {loginLink}
      </AuthLayout>
    );
  }

  return (
    <AuthLayout title={t("auth.invite.title")}>
      {done ? (
        <p role="status">
          {t(done === "new" ? "auth.invite.done_new" : "auth.invite.done_existing")}
        </p>
      ) : (
        <form
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <Field
            label={t("auth.invite.name_label")}
            autoComplete="name"
            value={fullName}
            onChange={setFullName}
            maxLength={120}
          />
          <label className="auth-check">
            <input
              type="checkbox"
              checked={existing}
              onChange={(event) => setExisting(event.target.checked)}
            />
            {t("auth.invite.existing")}
          </label>
          {existing ? null : (
            <Field
              label={t("auth.password.label")}
              type="password"
              autoComplete="new-password"
              hint={t("auth.password.hint")}
              value={password}
              onChange={setPassword}
              required
            />
          )}
          <FormError error={error} />
          <button type="submit" className="auth-primary" disabled={busy}>
            {t("auth.invite.submit")}
          </button>
        </form>
      )}
      {loginLink}
    </AuthLayout>
  );
}
