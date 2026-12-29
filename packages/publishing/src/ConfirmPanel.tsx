import { useEffect, useRef } from "react";
import type { ReactNode } from "react";

// A question asked before a change. It takes the focus when it opens; whoever closes it on
// Cancel gives the focus back to the button that opened it.
export function ConfirmPanel({
  labelledBy,
  children,
}: {
  labelledBy: string;
  children: ReactNode;
}) {
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => panel.current?.focus(), []);
  return (
    <div
      ref={panel}
      tabIndex={-1}
      role="alertdialog"
      aria-labelledby={labelledBy}
      className="publishing-confirm"
    >
      {children}
    </div>
  );
}
