import type { ReactNode } from "react";
import { useT } from "@menuly/i18n";
import type { Menu } from "./menuApi";
import type { MenuLoad } from "./useMenu";

// The loading and error states shared by the screens that read the menu.
export function LoadGate({
  load,
  retry,
  children,
}: {
  load: MenuLoad;
  retry: () => void;
  children: (menu: Menu) => ReactNode;
}) {
  const t = useT();
  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("menu.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  }
  return <>{children(load.menu)}</>;
}
