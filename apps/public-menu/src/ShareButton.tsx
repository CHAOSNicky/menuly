import type { Locale } from "@menuly/menu-render";
import { useEffect, useState } from "react";
import { strings } from "./strings";

// Shares the plain address of the menu: the phone's own share sheet, else a copy.
export function ShareButton({ locale, name }: { locale: Locale; name: string }) {
  const [said, setSaid] = useState("");

  useEffect(() => {
    if (!said) return;
    const timer = setTimeout(() => setSaid(""), 5000);
    return () => clearTimeout(timer);
  }, [said]);

  async function share() {
    setSaid("");
    const url = `${window.location.origin}/`;
    if ("share" in navigator) {
      try {
        await navigator.share({ title: name, url });
        return;
      } catch (error) {
        // The diner closed the sheet; anything else is tried as a copy.
        if (error instanceof DOMException && error.name === "AbortError") return;
      }
    }
    try {
      await navigator.clipboard.writeText(url);
      setSaid(strings[locale].copied);
    } catch {
      // Neither works: the address is shown, to be copied by hand.
      setSaid(url);
    }
  }

  return (
    <span className="menu-share">
      <button type="button" onClick={() => void share()}>
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 3 7 8l1.4 1.4L11 6.8V15h2V6.8l2.600 2.6L17 8ZM5 12v8h14v-8h-2v6H7v-6Z" />
        </svg>
        <span className="mr-sr">{strings[locale].share}</span>
      </button>
      <span role="status">{said}</span>
    </span>
  );
}
