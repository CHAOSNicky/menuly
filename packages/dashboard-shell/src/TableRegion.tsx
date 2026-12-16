import type { ReactNode } from "react";

// A table that scrolls sideways on a narrow screen. A scrollable area must take keyboard
// focus and have a name (WCAG 2.1.1; axe scrollable-region-focusable).
export function TableRegion({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="shell-table-wrap" role="region" aria-label={label} tabIndex={0}>
      {children}
    </div>
  );
}
