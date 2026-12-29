import { useState } from "react";
import type { Outcome } from "@menuly/dashboard-shell";
import type { MessageKey } from "@menuly/i18n";

// The answers the live page explains; anything else gets the general line.
const EXPLAINED: Record<string, MessageKey> = {
  already_cancelled: "ordering.error.already_cancelled",
  table_closed: "ordering.error.table_closed",
  being_made: "ordering.error.being_made",
  version_conflict: "ordering.error.version_conflict",
  nothing_to_confirm: "ordering.error.nothing_to_confirm",
  nothing_to_serve: "ordering.error.nothing_to_serve",
  table_not_empty: "ordering.error.table_not_empty",
  cancel_not_allowed: "ordering.error.cancel_not_allowed",
};

// On the kitchen screen each of these means the same to the cook: look again.
export const KITCHEN_EXPLAINED: Record<string, MessageKey> = {
  version_conflict: "kitchen.order_changed",
  already_cancelled: "kitchen.order_changed",
  not_in_kitchen: "kitchen.order_changed",
  order_served: "kitchen.order_changed",
  table_closed: "kitchen.order_changed",
};

// Runs one action of the page. Whatever it answers, the page then asks for what is current.
export function useAct(refresh: () => void, explained = EXPLAINED) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<MessageKey | null>(null);
  const act = async (run: () => Promise<Outcome<unknown>>) => {
    setBusy(true);
    setError(null);
    try {
      const result = await run();
      if (!result.ok) setError(explained[result.code ?? ""] ?? "ordering.failed");
    } catch {
      setError("ordering.failed");
    }
    setBusy(false);
    refresh();
  };
  return { busy, error, act };
}

export type Act = ReturnType<typeof useAct>["act"];
