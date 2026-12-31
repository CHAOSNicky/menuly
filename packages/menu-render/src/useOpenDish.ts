import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { MenuView } from "./types";

// The step the open dish page adds to the browser's history.
const STEP = "mrDish";
const onStep = () => (window.history.state as Record<string, unknown> | null)?.[STEP] === true;

// The dish whose page is open. Closing it puts the focus back on what opened it, with
// the list where it was. With phoneBack the phone's Back closes it too: opening a dish
// adds one step to the history, and a second dish keeps that step.
export function useOpenDish(view: MenuView, phoneBack = false) {
  const [id, setId] = useState<string | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const place = useRef(0);
  const leftover = useRef(false);
  const dish = view.categories.flatMap((c) => c.dishes).find((d) => d.id === id);

  useLayoutEffect(() => {
    if (id === null && opener.current) {
      opener.current.focus({ preventScroll: true });
      window.scrollTo(0, place.current);
      opener.current = null;
    }
  }, [id]);

  useEffect(() => {
    if (!phoneBack) return;
    // A reload with a dish open shows the list, so its step is taken back.
    if (!leftover.current && onStep()) window.history.back();
    leftover.current = true;
    // Any move through the history leaves the dish. The phone's Forward onto an old
    // dish step has no dish to show, so it goes back to the list's own step.
    const back = () => {
      if (!opener.current && onStep()) window.history.back();
      else setId(null);
    };
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, [phoneBack]);

  return {
    dish,
    show(next: string, from: HTMLElement) {
      if (!opener.current) {
        opener.current = from;
        place.current = window.scrollY;
        if (phoneBack) {
          // The page places the list itself; the browser's own restoring would be too early.
          window.history.scrollRestoration = "manual";
          window.history.pushState({ [STEP]: true }, "");
        }
      }
      setId(next);
    },
    close() {
      if (phoneBack && onStep()) window.history.back();
      else setId(null);
    },
  };
}
