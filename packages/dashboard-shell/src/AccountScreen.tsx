import { useT } from "@menuly/i18n";
import { LanguageSwitch } from "@menuly/auth-ui";
import { useNeedsTwoStep, useSession } from "./session";
import { TwoStepLink } from "./TwoStepLink";

export function AccountScreen() {
  const t = useT();
  const { session } = useSession();
  const needsTwoStep = useNeedsTwoStep();
  return (
    <>
      <h1>{t("shell.account.title")}</h1>
      <dl className="shell-details">
        <dt>{t("shell.account.name")}</dt>
        <dd>{session.user.full_name}</dd>
        <dt>{t("shell.account.email")}</dt>
        <dd>{session.user.email}</dd>
      </dl>
      <h2>{t("language.label")}</h2>
      <LanguageSwitch />
      {session.user.kind === "restaurant" ? (
        <>
          <h2>{t("shell.account.totp_setup")}</h2>
          {session.totp_enrolled ? (
            <p>{t("shell.account.totp_on")}</p>
          ) : needsTwoStep ? (
            <>
              <p>{t("shell.account.totp_hint")}</p>
              <TwoStepLink />
            </>
          ) : null}
        </>
      ) : null}
    </>
  );
}
