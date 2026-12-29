import { useEffect, useState } from "react";
import type { Beeper } from "./sounds";

const REPEAT_MS = 10_000;

// What a page sounds for: once for news, and again and again while something waits. It
// comes from a module, as a new one on each render would start the sound anew.
export interface SoundRules<V> {
  hasNews: (before: V | null, after: V) => boolean;
  needsRepeat: (view: V) => boolean;
}

// What outlasts the page: opening another screen and coming back keeps the sound on, and
// what arrived meanwhile still sounds.
interface Memory {
  on: boolean;
  seen: Map<string, unknown>;
}
const memories = new WeakMap<Beeper, Memory>();

function memoryOf(beeper: Beeper): Memory {
  const held = memories.get(beeper) ?? { on: false, seen: new Map<string, unknown>() };
  memories.set(beeper, held);
  return held;
}

// Plays the page's sounds once the person has switched them on, and keeps the screen on
// where the browser allows it, so the sounds are heard.
// `key` names the page and its restaurant, so that each remembers what it last saw.
export function useSounds<V>(key: string, view: V | null, beeper: Beeper, rules: SoundRules<V>) {
  const [on, setOn] = useState(() => memoryOf(beeper).on);
  const repeat = view !== null && rules.needsRepeat(view);

  useEffect(() => {
    if (!view) return;
    const memory = memoryOf(beeper);
    const before = (memory.seen.get(key) as V | undefined) ?? null;
    memory.seen.set(key, view);
    // A sound that starts repeating plays by itself below.
    const starts = rules.needsRepeat(view) && !(before && rules.needsRepeat(before));
    if (memory.on && !starts && rules.hasNews(before, view)) beeper.play();
  }, [key, view, beeper, rules]);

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
