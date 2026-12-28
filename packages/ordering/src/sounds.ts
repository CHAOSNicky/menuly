import type { LiveView } from "./ordersApi";

const IN_KITCHEN = new Set(["in_kitchen", "being_made", "ready"]);

// True while something waits for a person: the sound repeats until it is handled.
export function needsRepeat(view: LiveView): boolean {
  return (
    view.calls.some((c) => !c.answered) ||
    view.tables.some((t) => t.phones.some((p) => p.staff_called && !p.staff_on_the_way)) ||
    view.orders.some((o) => !o.closed && o.lines.some((l) => l.state === "waiting_for_staff"))
  );
}

const waitingTables = (view: LiveView) =>
  view.tables
    .filter((t) => t.phones.some((p) => p.state === "waiting_for_pin"))
    .map((t) => t.table_id);

const ordersWith = (view: LiveView, wanted: (state: string) => boolean) =>
  view.orders.filter((o) => o.lines.some((l) => wanted(l.state))).map((o) => o.id);

const kitchenOrders = (view: LiveView) => ordersWith(view, (s) => IN_KITCHEN.has(s));

// True when something arrived that is worth one sound: the first phone waiting at a table,
// or a new order for the kitchen. The first load brings nothing new.
export function hasNews(before: LiveView | null, after: LiveView): boolean {
  if (!before) return false;
  const tables = new Set(waitingTables(before));
  // An order the staff just confirmed is not news: it sounded while it waited for them.
  const orders = new Set(ordersWith(before, (s) => IN_KITCHEN.has(s) || s === "waiting_for_staff"));
  return (
    waitingTables(after).some((id) => !tables.has(id)) ||
    kitchenOrders(after).some((id) => !orders.has(id))
  );
}

export function nextSound(before: LiveView | null, after: LiveView): "none" | "once" | "repeat" {
  if (needsRepeat(after)) return "repeat";
  return hasNews(before, after) ? "once" : "none";
}

export interface Beeper {
  // Browsers allow sound only after a tap: call this from one.
  unlock: () => void;
  play: () => void;
}

export function createBeeper(): Beeper {
  let context: AudioContext | null = null;
  return {
    unlock() {
      if (typeof AudioContext === "undefined") return;
      context ??= new AudioContext();
      void context.resume();
    },
    play() {
      if (!context) return;
      // A sleeping tablet suspends the audio.
      void context.resume();
      const start = context.currentTime;
      // Two short tones, loud enough for a dining room.
      for (const [at, pitch] of [
        [0, 880],
        [0.25, 1175],
      ] as const) {
        const tone = context.createOscillator();
        const volume = context.createGain();
        volume.gain.value = 0.3;
        tone.frequency.value = pitch;
        tone.connect(volume).connect(context.destination);
        tone.start(start + at);
        tone.stop(start + at + 0.2);
      }
    },
  };
}
