import { createContext, useContext, useEffect, useRef, useState } from "react";
import type { Picture as View } from "../types";

// The width of a picture as wide as the menu, which is at most 30rem.
export const WIDE = "(max-width: 30rem) 85vw, 27.5rem";

// On the diner's own page a picture is asked for only when it is near the screen, so the
// first load stays inside its budget (QR-4): the browser's own lazy loading reaches far
// past the screen and along every row. A preview in a dashboard is left to the browser.
export const HoldPictures = createContext(false);
const MARGIN = "100px 0px";

// WebP where there is one, with the picture every browser shows (D-30).
export function Picture({
  picture,
  alt,
  eager = false,
  sizes,
}: {
  picture: View;
  alt: string;
  eager?: boolean;
  sizes?: string;
}) {
  const image = useRef<HTMLImageElement>(null);
  const hold = useContext(HoldPictures) && !eager && "IntersectionObserver" in window;
  const [seen, setSeen] = useState(false);
  const near = !hold || seen;
  useEffect(() => {
    if (near || !image.current) return;
    const watch = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setSeen(true);
      },
      { rootMargin: MARGIN },
    );
    watch.observe(image.current);
    return () => watch.disconnect();
  }, [near]);
  return (
    <picture>
      {near && picture.webpSrcSet ? (
        <source type="image/webp" srcSet={picture.webpSrcSet} sizes={sizes} />
      ) : null}
      <img
        ref={image}
        src={near ? picture.src : undefined}
        srcSet={near ? picture.srcSet : undefined}
        sizes={sizes}
        width={picture.width}
        height={picture.height}
        loading={eager ? undefined : "lazy"}
        alt={alt}
      />
    </picture>
  );
}
