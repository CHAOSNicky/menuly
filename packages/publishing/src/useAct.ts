import { useState } from "react";
import type { MessageKey } from "@menuly/i18n";

type Answer = { ok: boolean; status: number; code: string | undefined };

const REFUSALS: Record<string, MessageKey> = {
  not_published: "publishing.standing.not_live",
  already_paused: "publishing.standing.error.already_paused",
  not_paused: "publishing.standing.error.not_paused",
  already_churned: "publishing.standing.error.already_churned",
  version_conflict: "publishing.standing.error.version_conflict",
  date_too_early: "publishing.standing.error.date_too_early",
  date_too_late: "publishing.standing.error.date_too_late",
  test_restaurant_only: "publishing.standing.error.test_restaurant_only",
};

// One of the team's changes to a restaurant's standing: busy while it is sent, then said in
// words. A refusal keeps what was typed; `onChanged` reads the standing again.
export function useAct(onChanged: () => void) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState<MessageKey | null>(null);
  async function act(
    call: () => Promise<Answer>,
    message: MessageKey,
    // Said for a 400 or 422, which is about what was typed.
    invalid: MessageKey,
  ): Promise<boolean> {
    setBusy(true);
    setProblem(null);
    setDone(null);
    try {
      const result = await call();
      if (result.ok) {
        setDone(message);
        onChanged();
        return true;
      }
      const refusal = REFUSALS[result.code ?? ""];
      setProblem(
        refusal ??
          (result.status === 400 || result.status === 422
            ? invalid
            : result.status === 403
              ? "item.error.forbidden"
              : "auth.error.generic"),
      );
      // The standing is not what was shown.
      if (result.status === 409) onChanged();
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
    return false;
  }
  return { busy, problem, done, act, setProblem };
}
