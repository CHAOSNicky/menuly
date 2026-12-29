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

  // The slide that the track is on its way to; null while a person moves it.
  const target = useRef<number | null>(null);

  const move = useCallback(
    (next: number) => {
      const el = track.current;
      const slide = (next + slides.length) % slides.length;
      setIndex(slide);
      if (!el?.scrollTo) return;
      const left = slide * el.clientWidth;
      target.current = Math.abs(el.scrollLeft - left) > 1 ? slide : null;
      el.scrollTo({ left, behavior: reduced ? "auto" : "smooth" });
    },
    [reduced, slides.length],
  );

  useEffect(() => {
    if (!movable || stopped) return;
    const timer = setInterval(() => move(current + 1), INTERVAL);
    return () => clearInterval(timer);
  }, [movable, stopped, move, current]);

  const go = (next: number) => {
    setStopped(true);
    move(next);
  };
  const take = () => {
    setStopped(true);
    target.current = null;
  };
  // A swipe moves the track and the dots follow it; the track's own way to a slide does not
  // move them.
  const onScroll = () => {
    const el = track.current;
    if (!el || el.clientWidth === 0) return;
    if (target.current !== null) {
      if (Math.abs(el.scrollLeft - target.current * el.clientWidth) <= 1) target.current = null;
      return;
    }
    if (stopped) setIndex(Math.round(el.scrollLeft / el.clientWidth));
  };

  return (
    <section className="mr-slides" aria-label={label} lang={locale}>
      <div
        className="mr-track"
        ref={track}
        onPointerDown={take}
        onTouchStart={take}
        onWheel={take}
        onFocus={take}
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
