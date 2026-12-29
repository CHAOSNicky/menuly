import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

// What the last change came to.
export function Said({ done, problem }: { done: MessageKey | null; problem: MessageKey | null }) {
  const t = useT();
  return (
    <>
      {done ? (
        <p role="status" className="shell-ok">
          {t(done)}
        </p>
      ) : null}
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
    </>
  );
}
