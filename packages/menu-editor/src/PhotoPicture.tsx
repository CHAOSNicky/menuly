import { useCallback } from "react";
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
