import { useEffect, useState } from "react";
import type { LiveView } from "./ordersApi";
import { hasNews, needsRepeat } from "./sounds";
import type { Beeper } from "./sounds";

const REPEAT_MS = 10_000;

// What outlasts the page: opening another screen and coming back keeps the sound on, and
// what arrived meanwhile still sounds.
interface Memory {
  on: boolean;
  seen: Map<string, LiveView>;
}
const memories = new WeakMap<Beeper, Memory>();

function memoryOf(beeper: Beeper): Memory {
  const held = memories.get(beeper) ?? { on: false, seen: new Map<string, LiveView>() };
  memories.set(beeper, held);
  return held;
}

// Plays the page's sounds once the person has switched them on, and keeps the screen on
// where the browser allows it, so the sounds are heard.
export function useSounds(rid: string, view: LiveView | null, beeper: Beeper) {
  const [on, setOn] = useState(() => memoryOf(beeper).on);
  const repeat = view !== null && needsRepeat(view);

  useEffect(() => {
    if (!view) return;
    const memory = memoryOf(beeper);
    const before = memory.seen.get(rid) ?? null;
    memory.seen.set(rid, view);
    // A sound that starts repeating plays by itself below.
    const starts = needsRepeat(view) && !(before && needsRepeat(before));
    if (memory.on && !starts && hasNews(before, view)) beeper.play();
  }, [rid, view, beeper]);

  useEffect(() => {
    if (!on || !repeat) return;
    beeper.play();
    const timer = window.setInterval(() => beeper.play(), REPEAT_MS);
    return () => window.clearInterval(timer);
  }, [on, repeat, beeper]);

  useEffect(() => {
    if (!on || !("wakeLock" in navigator)) return;
    let lock: WakeLockSentinel | null = null;
    const hold = () => {
      if (document.visibilityState !== "visible") return;
      navigator.wakeLock.request("screen").then(
        (held) => (lock = held),
        () => undefined,
      );
    };
    hold();
    document.addEventListener("visibilitychange", hold);
    return () => {
      document.removeEventListener("visibilitychange", hold);
      void lock?.release();
    };
  }, [on]);

  const switchOn = () => {
    beeper.unlock();
    memoryOf(beeper).on = true;
    setOn(true);
  };
  return { on, switchOn };
}
