import { useState } from "react";
import { useT } from "@menuly/i18n";
import { AuthLayout } from "./AuthLayout";

// The recovery codes are shown this once; the API returns them no other time.
export function RecoveryCodesScreen({
  codes,
  onStored,
}: {
  codes: readonly string[];
  onStored: () => void;
}) {
  const t = useT();
  const [stored, setStored] = useState(false);
  return (
    <AuthLayout title={t("auth.recovery.title")}>
      <p>{t("auth.recovery.intro")}</p>
      <ol className="auth-codes">
        {codes.map((code) => (
          <li key={code}>
            <code>{code}</code>
          </li>
        ))}
      </ol>
      <label className="auth-check">
        <input
          type="checkbox"
          checked={stored}
          onChange={(event) => setStored(event.target.checked)}
        />
        {t("auth.recovery.stored")}
      </label>
      <button type="button" className="auth-primary" disabled={!stored} onClick={onStored}>
        {t("common.continue")}
      </button>
    </AuthLayout>
  );
}
