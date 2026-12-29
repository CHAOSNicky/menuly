import { lazy, Suspense } from "react";
import { palette } from "./colours";
import "./parts/parts.css";
import type { MenuProps } from "./types";

// A design's code and fonts load only when that design is shown (QR-4).
const DESIGNS = {
  ember: lazy(() => import("./ember/Ember")),
  blossom: lazy(() => import("./blossom/Blossom")),
};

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
      <Suspense fallback={props.loading ?? null}>
        <Design {...props} />
      </Suspense>
    </div>
  );
}
