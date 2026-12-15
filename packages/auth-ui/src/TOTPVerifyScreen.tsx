import { useState } from "react";
import { useT } from "@menuly/i18n";
import { AuthLayout } from "./AuthLayout";
import { useAuth } from "./context";
import { Field } from "./Field";
import { FormError } from "./FormError";
import { LogoutButton } from "./LogoutButton";
import { errorKey } from "./strings";
import { useAction } from "./useAction";

export function TOTPVerifyScreen() {
  const t = useT();
  const { client, refresh } = useAuth();
  const [recovery, setRecovery] = useState(false);
  const [code, setCode] = useState("");
  const { busy, error, setError, submit } = useAction(async () => {
    const { response, error: problem } = await client.POST("/api/auth/totp/verify", {
      body: recovery ? { recovery_code: code } : { code },
    });
    if (response.ok) {
      await refresh();
      return null;
    }
    const kind = problem?.code;
    if (kind === "invalid_code") return "auth.totp.error_invalid";
    if (kind === "unauthenticated" || kind === "mfa_verified") {
      // The session ended or is verified already: the gate moves on.
      await refresh();
      return null;
    }
    return errorKey(response.status, kind);
  });

  return (
    <AuthLayout title={t("auth.totp.verify_title")}>
      <p>{t("auth.totp.verify_intro")}</p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <Field
          label={t(recovery ? "auth.totp.recovery_label" : "auth.totp.code_label")}
          autoComplete="one-time-code"
          inputMode={recovery ? "text" : "numeric"}
          value={code}
          onChange={setCode}
          required
        />
        <FormError error={error} />
        <button type="submit" className="auth-primary" disabled={busy}>
          {t("auth.totp.verify_submit")}
        </button>
      </form>
      <p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setRecovery(!recovery);
            setCode("");
            setError(null);
          }}
        >
          {t(recovery ? "auth.totp.use_app" : "auth.totp.use_recovery")}
        </button>
      </p>
      <p>
        <LogoutButton />
      </p>
    </AuthLayout>
  );
}
