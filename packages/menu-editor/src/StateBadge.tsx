import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { MenuItem } from "./menuApi";

const STATE: Record<string, MessageKey> = {
  draft: "menu.item.draft",
  internal_review: "menu.item.state.internal_review",
  awaiting_approval: "menu.item.state.awaiting_approval",
  changes_requested: "menu.item.state.changes_requested",
  approved: "menu.item.state.approved",
};

// The state of an item's content: its open revision, otherwise Approved, otherwise nothing
// (Staff and Support do not see revisions).
export function StateBadge({ item }: { item: MenuItem }) {
  const t = useT();
  const key = item.draft ? STATE[item.draft.state] : item.approved ? STATE["approved"] : undefined;
  return key ? <span className="menu-badge">{t(key)}</span> : null;
}
