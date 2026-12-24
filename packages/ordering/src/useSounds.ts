import { useEffect, useRef, useState } from "react";
import type { LiveView } from "./ordersApi";
import { hasNews, needsRepeat } from "./sounds";
import type { Beeper } from "./sounds";

const REPEAT_MS = 10_000;

// Plays the page's sounds once the person has switched them on, and keeps the screen on
// where the browser allows it, so the sounds are heard.
export function useSounds(view: LiveView | null, beeper: Beeper) {
  const [on, setOn] = useState(false);
  const onRef = useRef(false);
  const seen = useRef<LiveView | null>(null);
  const repeat = view !== null && needsRepeat(view);

  useEffect(() => {
    if (!view) return;
    const before = seen.current;
    seen.current = view;
    // A sound that starts repeating plays by itself below.
    const starts = needsRepeat(view) && !(before && needsRepeat(before));
    if (onRef.current && !starts && hasNews(before, view)) beeper.play();
  }, [view, beeper]);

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
    onRef.current = true;
    setOn(true);
  };
  return { on, switchOn };
}
