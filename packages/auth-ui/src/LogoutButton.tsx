import { useState } from "react";
import { useT } from "@menuly/i18n";
import { useAuth } from "./context";
import { FormError } from "./FormError";

export function LogoutButton() {
  const t = useT();
  const { client, refresh } = useAuth();
  const [failed, setFailed] = useState(false);
  async function logout() {
    setFailed(false);
    try {
      await client.POST("/api/auth/logout");
    } catch {
      setFailed(true);
      return;
    }
    await refresh();
  }
  return (
    <>
      <button type="button" className="auth-link-button" onClick={() => void logout()}>
        {t("auth.logout")}
      </button>
      <FormError error={failed ? "auth.error.generic" : null} />
    </>
  );
}
