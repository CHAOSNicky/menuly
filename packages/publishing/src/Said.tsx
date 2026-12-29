import { useEffect, useRef } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

// What the last change came to. The focus goes to a success, and to a refusal only when
// what was focused is gone.
export function Said({ done, problem }: { done: MessageKey | null; problem: MessageKey | null }) {
  const t = useT();
  const success = useRef<HTMLParagraphElement>(null);
  const refusal = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (done) success.current?.focus();
  }, [done]);
  useEffect(() => {
    if (problem && document.activeElement === document.body) refusal.current?.focus();
  }, [problem]);
  return (
    <>
      {done ? (
        <p ref={success} tabIndex={-1} role="status" className="shell-ok">
          {t(done)}
        </p>
      ) : null}
      {problem ? (
        <p ref={refusal} tabIndex={-1} role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
    </>
  );
}
