import { useT } from "@menuly/i18n";

// A saved photo of a dish. The address checks the login and leads to the picture, so a
// page left open keeps working.
export function PhotoPicture({
  api,
  rid,
  versionId,
  dish,
  thumb = false,
  lazy = false,
}: {
  api: "restaurant" | "admin";
  rid: string;
  versionId: string;
  dish: string;
  // A small one of a list, loaded when it comes near.
  thumb?: boolean;
  // A full one of a long page, loaded when it comes near.
  lazy?: boolean;
}) {
  const t = useT();
  const prefix = api === "admin" ? "/api/admin/restaurants" : "/api/restaurants";
  const url = (width: number) => `${prefix}/${rid}/photo-versions/${versionId}/image?w=${width}`;
  const alt = t("photo.alt", { dish });
  if (thumb) return <img className="menu-photo" loading="lazy" src={url(320)} alt={alt} />;
  return (
    <img
      className="menu-photo"
      loading={lazy ? "lazy" : undefined}
      src={url(640)}
      srcSet={`${url(320)} 320w, ${url(640)} 640w, ${url(1280)} 1280w`}
      sizes="(max-width: 30rem) 100vw, 20rem"
      alt={alt}
    />
  );
}
