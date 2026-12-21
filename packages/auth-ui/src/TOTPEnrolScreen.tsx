import { useEffect, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router";
import { useT } from "@menuly/i18n";
import type { components } from "@menuly/api-client";
import { AuthLayout } from "./AuthLayout";
import { useAuth } from "./context";
import { Field } from "./Field";
import { FormError } from "./FormError";
import { LogoutButton } from "./LogoutButton";
import { RecoveryCodesScreen } from "./RecoveryCodesScreen";
import { returnPathOf } from "./returnPath";
import { errorKey } from "./strings";
import { useAction } from "./useAction";

type Enrolment = components["schemas"]["TOTPEnrolment"];

export function TOTPEnrolScreen() {
  const t = useT();
  const navigate = useNavigate();
  const location = useLocation();
  const { app, client, refresh, state } = useAuth();
  const needsPassword = app === "restaurant";
  const [password, setPassword] = useState("");
  const [enrolment, setEnrolment] = useState<Enrolment | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<readonly string[] | null>(null);
  const started = useRef(false);

  const start = useAction(async () => {
    const { data, response, error } = await client.POST("/api/auth/totp/enrolment", {
      ...(needsPassword ? { body: { current_password: password } } : {}),
    });
    if (data) {
      setEnrolment(data);
      setPassword("");
      return null;
    }
    if (error?.code === "factor_enrolled") return "auth.enrol.already";
    if (error?.code === "invalid_credentials") return "auth.login.error";
    return errorKey(response.status, error?.code);
  });

  const startSubmit = start.submit;

  // At admin. the enrolment starts at once, in the session that waits for it; the
  // guard keeps a StrictMode remount from replacing the secret that is shown.
  useEffect(() => {
    if (needsPassword || started.current) return;
    started.current = true;
    void startSubmit();
  }, [needsPassword, startSubmit]);

  const confirm = useAction(async () => {
    const { data, response, error } = await client.POST("/api/auth/totp/enrolment/confirm", {
      body: { code },
    });
    if (data) {
      setCodes(data.recovery_codes);
      return null;
    }
    if (error?.code === "invalid_code") return "auth.totp.error_invalid";
    if (error?.code === "factor_enrolled") return "auth.enrol.already";
    return errorKey(response.status, error?.code);
  });

  if (codes) {
    return (
      <RecoveryCodesScreen
        codes={codes}
        onStored={() => {
          // Read the verified session first, so the gate does not send it back here.
          void refresh().then(() =>
            navigate(returnPathOf(location.state) ?? "/", { replace: true }),
          );
        }}
      />
    );
  }

  return (
    <AuthLayout title={t("auth.enrol.title")}>
      {enrolment ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (code.trim() !== "") void confirm.submit();
          }}
        >
          <p>{t("auth.enrol.scan")}</p>
          <img
            className="auth-qr"
            alt={t("auth.enrol.qr_alt")}
            src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(enrolment.qr_svg)}`}
          />
          <p>{t("auth.enrol.secret_intro")}</p>
          <p>
            <code className="auth-secret">{enrolment.secret_base32}</code>
          </p>
          <Field
            label={t("auth.enrol.confirm_label")}
            autoComplete="one-time-code"
            inputMode="numeric"
            value={code}
            onChange={setCode}
            required
          />
          <FormError error={confirm.error} />
          <button type="submit" className="auth-primary" disabled={confirm.busy}>
            {t("auth.enrol.confirm_submit")}
          </button>
        </form>
      ) : needsPassword ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void start.submit();
          }}
        >
          <p>{t("auth.enrol.password_intro")}</p>
          <Field
            label={t("auth.password.label")}
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={setPassword}
            required
          />
          <FormError error={start.error} />
          <button type="submit" className="auth-primary" disabled={start.busy}>
            {t("common.continue")}
          </button>
        </form>
      ) : (
        <>
          <p>{t(start.error ? start.error : "auth.enrol.preparing")}</p>
          {start.error ? (
            <button type="button" className="auth-primary" onClick={() => void start.submit()}>
              {t("common.retry")}
            </button>
          ) : null}
        </>
      )}
      {state.status === "pending" ? (
        <p>
          <LogoutButton />
        </p>
      ) : null}
    </AuthLayout>
  );
}
