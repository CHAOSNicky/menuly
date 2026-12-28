import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { t } from "../strings";
import { Left, Pause, Play, Right } from "./icons";
import type { Locale } from "../types";

const INTERVAL = 4500;
const STILL = "(prefers-reduced-motion: reduce)";

function useReducedMotion() {
  const subscribe = useCallback((changed: () => void) => {
    const query = window.matchMedia?.(STILL);
    query?.addEventListener("change", changed);
    return () => query?.removeEventListener("change", changed);
  }, []);
  return useSyncExternalStore(subscribe, () => window.matchMedia?.(STILL).matches ?? false);
}

// The slides at the top (design note 8). They move by themselves only with effects on and
// no wish for less motion, stop at the first touch or focus, and can be paused.
export function Slides({
  slides,
  label,
  effects,
  locale,
}: {
  slides: { id: string; content: React.ReactNode }[];
  label: string;
  effects: boolean;
  locale: Locale;
}) {
  const track = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);
  const [stopped, setStopped] = useState(false);
  const reduced = useReducedMotion();
  const many = slides.length > 1;
  const movable = many && effects && !reduced;
  const current = Math.min(index, slides.length - 1);

  useEffect(() => {
    if (!movable || stopped) return;
    const timer = setInterval(() => setIndex((i) => (i + 1) % slides.length), INTERVAL);
    return () => clearInterval(timer);
  }, [movable, stopped, slides.length]);

  useEffect(() => {
    const el = track.current;
    el?.scrollTo?.({ left: current * el.clientWidth, behavior: reduced ? "auto" : "smooth" });
  }, [current, reduced]);

  const stop = () => setStopped(true);
  const go = (next: number) => {
    stop();
    setIndex((next + slides.length) % slides.length);
  };
  // A swipe moves the track; the dots follow it.
  const onScroll = () => {
    const el = track.current;
    if (stopped && el && el.clientWidth > 0) setIndex(Math.round(el.scrollLeft / el.clientWidth));
  };

  return (
    <section className="mr-slides" aria-label={label} lang={locale}>
      <div
        className="mr-track"
        ref={track}
        onPointerDown={stop}
        onTouchStart={stop}
        onFocus={stop}
        onScroll={onScroll}
      >
        {slides.map((slide) => (
          <div className="mr-slide" key={slide.id}>
            {slide.content}
          </div>
        ))}
      </div>
      {many ? (
        <div className="mr-slide-controls">
          {slides.map((slide, i) => (
            <button
              key={slide.id}
              type="button"
              className="mr-dot"
              aria-label={t(locale, "slide", { n: String(i + 1) })}
              aria-current={i === current}
              onClick={() => go(i)}
            />
          ))}
          {movable ? (
            <button type="button" className="mr-pause" onClick={() => setStopped((s) => !s)}>
              {stopped ? <Play /> : <Pause />}
              <span className="mr-sr">{t(locale, stopped ? "play" : "pause")}</span>
            </button>
          ) : null}
          <span className="mr-arrows">
            <button type="button" onClick={() => go(current - 1)}>
              <Left />
              <span className="mr-sr">{t(locale, "previous")}</span>
            </button>
            <button type="button" onClick={() => go(current + 1)}>
              <Right />
              <span className="mr-sr">{t(locale, "next")}</span>
            </button>
          </span>
        </div>
      ) : null}
    </section>
  );
}
