import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import { useNeedsTwoStep } from "./session";

// The link to the optional two-step enrolment; nothing for anyone it does not concern.
export function TwoStepLink() {
  const t = useT();
  if (!useNeedsTwoStep()) return null;
  return (
    <p className="shell-notice">
      <Link to="/totp/enrol">{t("shell.account.totp_setup")}</Link>
    </p>
  );
}
