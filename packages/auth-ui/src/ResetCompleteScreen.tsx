import { useState } from "react";
import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import { AuthLayout } from "./AuthLayout";
import { useAuth } from "./context";
import { Field } from "./Field";
import { FormError } from "./FormError";
import { errorKey, passwordLengthOk } from "./strings";
import { useAction } from "./useAction";

export function ResetCompleteScreen({
  token,
  onRequestNew,
}: {
  token: string;
  onRequestNew: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [password, setPassword] = useState("");
  const [done, setDone] = useState(false);
  const [invalid, setInvalid] = useState(false);
  const { busy, error, submit } = useAction(async () => {
    if (!passwordLengthOk(password)) return "auth.error.password_length";
    const { response, error: problem } = await client.POST("/api/auth/password-reset/complete", {
      body: { token, password },
    });
    if (response.status === 204) {
      setDone(true);
      return null;
    }
    if (problem?.code === "invalid_token") {
      setInvalid(true);
      return "auth.token.invalid";
    }
    if (response.status === 422) return "auth.error.password_length";
    return errorKey(response.status, problem?.code);
  });

  return (
    <AuthLayout title={t("auth.reset_complete.title")}>
      {done ? (
        <p role="status">{t("auth.reset_complete.done")}</p>
      ) : (
        <form
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <Field
            label={t("auth.password.new_label")}
            type="password"
            autoComplete="new-password"
            hint={t("auth.password.hint")}
            value={password}
            onChange={setPassword}
            required
          />
          <FormError error={error} />
          <button type="submit" className="auth-primary" disabled={busy}>
            {t("auth.reset_complete.submit")}
          </button>
        </form>
      )}
      <p>
        {invalid ? (
          <Link to="/reset" onClick={onRequestNew}>
            {t("auth.reset_complete.request_new")}
          </Link>
        ) : null}{" "}
        <Link to="/login">{t("common.back_to_login")}</Link>
      </p>
    </AuthLayout>
  );
}
