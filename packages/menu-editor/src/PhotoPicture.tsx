import { useCallback, useState } from "react";
import { useT } from "@menuly/i18n";
import type { MenuApiKind } from "./menuApi";

// A saved photo of a dish. The address checks the login and leads to the picture, so a
// page left open keeps working.
export function PhotoPicture({
  api,
  rid,
  versionId,
  dish,
  thumb = false,
}: {
  api: MenuApiKind;
  rid: string;
  versionId: string;
  dish: string;
  // A small one of a list, loaded when it comes near.
  thumb?: boolean;
}) {
  const t = useT();
  const prefix = api === "admin" ? "/api/admin/restaurants" : "/api/restaurants";
  const url = (width: number) => `${prefix}/${rid}/photo-versions/${versionId}/image?w=${width}`;
  const alt = t("photo.alt", { dish });
  if (thumb) return <img className="menu-photo" src={url(320)} loading="lazy" alt={alt} />;
  return (
    <img
      className="menu-photo"
      src={url(640)}
      srcSet={`${url(320)} 320w, ${url(640)} 640w, ${url(1280)} 1280w`}
      sizes="(max-width: 30rem) 100vw, 20rem"
      alt={alt}
    />
  );
}

// The picture of a file that is picked but not saved.
export function FilePicture({ file, dish }: { file: File; dish: string }) {
  const t = useT();
  const show = useCallback(
    (img: HTMLImageElement | null) => {
      if (!img) return;
      const url = URL.createObjectURL(file);
      img.src = url;
      return () => URL.revokeObjectURL(url);
    },
    [file],
  );
  return <img className="menu-photo" ref={show} decoding="async" alt={t("photo.alt", { dish })} />;
}

// How wide a small preview is made, in pixels.
const PREVIEW_WIDTH = 320;

// Small previews are made one after the other: each decodes a whole picture.
let previews: Promise<void> = Promise.resolve();

// The picture of a file in a list of many: a small copy is drawn and the full picture let
// go, so that sixty camera photos fit in a phone's memory. Where no copy can be made, the
// file itself is shown.
export function FileThumbnail({ file, dish }: { file: File; dish: string }) {
  const t = useT();
  const [whole, setWhole] = useState(false);
  const draw = useCallback(
    (canvas: HTMLCanvasElement | null) => {
      if (!canvas) return;
      let wanted = true;
      previews = previews.then(async () => {
        if (!wanted) return;
        try {
          const bitmap = await createImageBitmap(file, { resizeWidth: PREVIEW_WIDTH });
          try {
            const context = wanted ? canvas.getContext("2d") : null;
            if (context) {
              canvas.width = bitmap.width;
              canvas.height = bitmap.height;
              context.drawImage(bitmap, 0, 0);
            } else if (wanted) setWhole(true);
          } finally {
            bitmap.close();
          }
        } catch {
          if (wanted) setWhole(true);
        }
      });
      return () => {
        wanted = false;
      };
    },
    [file],
  );
  if (whole || typeof createImageBitmap !== "function") {
    return <FilePicture file={file} dish={dish} />;
  }
  return (
    <canvas ref={draw} className="menu-photo" role="img" aria-label={t("photo.alt", { dish })} />
  );
}
