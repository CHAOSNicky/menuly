import { useT } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { TwoStepLink } from "./TwoStepLink";

// The start page both dashboards share until their own screens replace it.
export function Home() {
  const t = useT();
  const { app, state } = useAuth();
  return (
    <>
      <h1>{t(app === "admin" ? "home.admin.title" : "home.restaurant.title")}</h1>
      {state.status === "signed_in" ? (
        <p>{t("home.signed_in_as", { name: state.session.user.full_name })}</p>
      ) : null}
      <TwoStepLink />
    </>
  );
}
