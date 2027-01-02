import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

// The error state of a screen: what failed and a way to try again.
export function LoadError({ message, onRetry }: { message: MessageKey; onRetry: () => void }) {
  const t = useT();
  return (
    <>
      <p role="alert" className="auth-error">
        {t(message)}
      </p>
      <button type="button" className="auth-link-button" onClick={onRetry}>
        {t("common.retry")}
      </button>
    </>
  );
}
