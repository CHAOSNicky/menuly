import type { Picture as View } from "../types";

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
  return (
    <picture>
      {picture.webpSrcSet ? (
        <source type="image/webp" srcSet={picture.webpSrcSet} sizes={sizes} />
      ) : null}
      <img
        src={picture.src}
        srcSet={picture.srcSet}
        sizes={sizes}
        width={picture.width}
        height={picture.height}
        loading={eager ? undefined : "lazy"}
        alt={alt}
      />
    </picture>
  );
}
