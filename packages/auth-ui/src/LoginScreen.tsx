import { useState } from "react";
import { Link } from "react-router";
import { useLocale, useT } from "@menuly/i18n";
import { AuthLayout } from "./AuthLayout";
import { useAuth } from "./context";
import { Field } from "./Field";
import { FormError } from "./FormError";
import { chosenLocale, clearLocaleChosen, storeLocale } from "./strings";
import { useAction } from "./useAction";

export function LoginScreen() {
  const t = useT();
  const { setLocale } = useLocale();
  const { client, refresh } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const { busy, error, submit } = useAction(async () => {
    const uiLocale = chosenLocale();
    const {
      data,
      response,
      error: problem,
    } = await client.POST("/api/auth/login", {
      body: { email, password, ...(uiLocale ? { ui_locale: uiLocale } : {}) },
    });
    if (response.status === 429) return "auth.error.throttled";
    if (problem?.code === "busy") return "auth.error.busy";
    // The server sends this only after a correct password, so it reveals no account.
    if (problem?.code === "restaurant_access_closed") return "auth.error.access_closed";
    // One message for every other refusal: no account enumeration.
    if (!data) return response.status >= 500 ? "auth.error.generic" : "auth.login.error";
    // After login the user's stored setting wins.
    clearLocaleChosen();
    setLocale(data.user.ui_locale);
    storeLocale(data.user.ui_locale);
    await refresh();
    return null;
  });

  return (
    <AuthLayout title={t("auth.login.title")}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <Field
          label={t("auth.email.label")}
          type="email"
          autoComplete="username"
          value={email}
          onChange={setEmail}
          required
        />
        <Field
          label={t("auth.password.label")}
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={setPassword}
          required
        />
        <FormError error={error} />
        <button type="submit" className="auth-primary" disabled={busy}>
          {t("auth.login.submit")}
        </button>
      </form>
      <p>
        <Link to="/reset">{t("auth.login.forgot")}</Link>
      </p>
    </AuthLayout>
  );
}
