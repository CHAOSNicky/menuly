import { useT } from "@menuly/i18n";
import { LanguageSwitch, LogoutButton, useAuth } from "@menuly/auth-ui";

// Placeholder home that T6 replaces.
export function Home() {
  const t = useT();
  const { state } = useAuth();
  return (
    <main>
      <h1>{t("home.restaurant.title")}</h1>
      {state.status === "signed_in" ? (
        <p>{t("home.signed_in_as", { name: state.session.user.full_name })}</p>
      ) : null}
      <LanguageSwitch />
      <LogoutButton />
    </main>
  );
}
