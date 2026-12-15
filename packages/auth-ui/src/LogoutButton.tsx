import { useT } from "@menuly/i18n";
import { useAuth } from "./context";

export function LogoutButton() {
  const t = useT();
  const { client, refresh } = useAuth();
  async function logout() {
    try {
      await client.POST("/api/auth/logout");
    } finally {
      await refresh();
    }
  }
  return (
    <button type="button" className="auth-link-button" onClick={() => void logout()}>
      {t("auth.logout")}
    </button>
  );
}
