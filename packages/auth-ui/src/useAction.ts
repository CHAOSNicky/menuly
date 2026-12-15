import { useCallback, useEffect, useRef, useState } from "react";
import type { MessageKey } from "@menuly/i18n";

// Runs a form action. The action returns the message key of its error, or null on
// success; a thrown error (the network) becomes the generic message.
export function useAction(run: () => Promise<MessageKey | null>) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<MessageKey | null>(null);
  const runRef = useRef(run);
  useEffect(() => {
    runRef.current = run;
  });
  const submit = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      setError(await runRef.current());
    } catch {
      setError("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }, []);
  return { busy, error, setError, submit };
}
