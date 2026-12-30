import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

export function LoadFailed({ message, onRetry }: { message: MessageKey; onRetry: () => void }) {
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
