import type { MessageKey } from "@menuly/i18n";
import type { Menu } from "./menuApi";

// What a Save says: diners see it, or will when the menu is back; before the
// menu is live, notLive.
export function savedKey(state: Menu["live_state"], notLive: MessageKey): MessageKey {
  if (state === "live") return "save.live";
  return state === "paused" ? "save.paused" : notLive;
}
