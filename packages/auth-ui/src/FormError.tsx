import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

export function FormError({ error }: { error: MessageKey | null }) {
  const t = useT();
  return error ? (
    <p role="alert" className="auth-error">
      {t(error)}
    </p>
  ) : null;
}
