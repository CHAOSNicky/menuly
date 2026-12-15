import { useState } from "react";
import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import { AuthLayout } from "./AuthLayout";
import { useAuth } from "./context";
import { Field } from "./Field";
import { FormError } from "./FormError";
import { errorKey } from "./strings";
import { useAction } from "./useAction";

export function ResetRequestScreen() {
  const t = useT();
  const { client } = useAuth();
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const { busy, error, submit } = useAction(async () => {
    const { response, error: problem } = await client.POST("/api/auth/password-reset", {
      body: { email },
    });
    if (response.status === 202) {
      setSent(true);
      return null;
    }
    return errorKey(response.status, problem?.code);
  });

  return (
    <AuthLayout title={t("auth.reset_request.title")}>
      {sent ? (
        <p role="status">{t("auth.reset_request.sent")}</p>
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <p>{t("auth.reset_request.intro")}</p>
          <Field
            label={t("auth.email.label")}
            type="email"
            autoComplete="username"
            value={email}
            onChange={setEmail}
            required
          />
          <FormError error={error} />
          <button type="submit" className="auth-primary" disabled={busy}>
            {t("auth.reset_request.submit")}
          </button>
        </form>
      )}
      <p>
        <Link to="/login">{t("common.back_to_login")}</Link>
      </p>
    </AuthLayout>
  );
}
