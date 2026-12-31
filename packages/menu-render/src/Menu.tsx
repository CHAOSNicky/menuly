import { lazy, Suspense, useLayoutEffect } from "react";
import { palette } from "./colours";
import "./parts/parts.css";
import { HoldPictures } from "./parts/Picture";
import type { MenuProps } from "./types";

// A design's code and fonts load only when that design is shown (QR-4).
const DESIGNS = {
  ember: lazy(() => import("./ember/Ember")),
  blossom: lazy(() => import("./blossom/Blossom")),
};

// Inside the design's boundary, so it runs only once the design is there, and before it
// is painted: what it replaces can leave without ever standing beside it.
function Drawn({ onDrawn }: { onDrawn: () => void }) {
  useLayoutEffect(() => onDrawn(), [onDrawn]);
  return null;
}

export function Menu(props: MenuProps) {
  const { view, locale } = props;
  const Design = DESIGNS[view.template];
  return (
    <div
      className="mr-menu"
      lang={locale}
      data-preview={props.preview ? true : undefined}
      style={palette(view.template, view.mainColour, view.accentColour)}
    >
      <HoldPictures value={props.holdPictures ?? false}>
        <Suspense fallback={props.loading ?? null}>
          <Design {...props} />
          {props.onDrawn ? <Drawn onDrawn={props.onDrawn} /> : null}
        </Suspense>
      </HoldPictures>
    </div>
  );
}
