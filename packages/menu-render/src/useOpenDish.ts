import { useLayoutEffect, useRef, useState } from "react";
import type { MenuView } from "./types";

// The dish whose page is open. Closing it puts the focus back on what opened it.
export function useOpenDish(view: MenuView) {
  const [id, setId] = useState<string | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const dish = view.categories.flatMap((c) => c.dishes).find((d) => d.id === id);

  useLayoutEffect(() => {
    if (id === null && opener.current) {
      opener.current.focus();
      opener.current = null;
    }
  }, [id]);

  return {
    dish,
    show(next: string, from: HTMLElement) {
      opener.current ??= from;
      setId(next);
    },
    close: () => setId(null),
  };
}
