import { useCallback } from "react";
import type { Dispatch, SetStateAction } from "react";
import { useT } from "@menuly/i18n";
import type { components } from "@menuly/api-client";
import { FileField } from "./FileField";
import type { Pick } from "./FileField";
import { FilePicture, PhotoPicture } from "./PhotoPicture";
import type { MenuApiKind } from "./menuApi";

export type MenuPhoto = components["schemas"]["MenuPhoto"];

// What the person chose for the dish's photo. Nothing is saved before the dish's Save.
export interface PhotoValue {
  remove: boolean;
  pick: Pick | null;
  // Only the team: the photo as the restaurant sent it, when it was edited (D-66).
  original: Pick | null;
}

export const NO_PHOTO_CHANGE: PhotoValue = { remove: false, pick: null, original: null };

// Files a preview cannot show.
const NOT_A_PICTURE = new Set(["heic_not_supported", "wrong_type"]);

// The photo of a dish's page: the picture, and adding, changing or removing it.
export function PhotoField({
  api,
  rid,
  dish,
  photo,
  value,
  onChange,
  error,
}: {
  api: MenuApiKind;
  rid: string;
  // The dish's name, for the picture's text.
  dish: string;
  photo: MenuPhoto | null;
  value: PhotoValue;
  onChange: Dispatch<SetStateAction<PhotoValue>>;
  error?: string | null;
}) {
  const t = useT();
  const { pick, remove } = value;
  const onPick = useCallback(
    (action: SetStateAction<Pick | null>) =>
      onChange((v) => {
        const next = typeof action === "function" ? action(v.pick) : action;
        if (next === v.pick) return v;
        // The photo as received belongs to one file.
        const original = next?.file === v.pick?.file ? v.original : null;
        return { pick: next, original, remove: false };
      }),
    [onChange],
  );
  const onOriginal = useCallback(
    (action: SetStateAction<Pick | null>) =>
      onChange((v) => {
        const next = typeof action === "function" ? action(v.original) : action;
        return next === v.original ? v : { ...v, original: next };
      }),
    [onChange],
  );
  const shown = !pick && !remove ? photo : null;

  return (
    <fieldset className="menu-photo-field">
      <legend>{t("photo.title")}</legend>
      {pick && !NOT_A_PICTURE.has(pick.code ?? "") ? (
        <FilePicture file={pick.file} dish={dish} />
      ) : null}
      {shown ? <PhotoPicture api={api} rid={rid} versionId={shown.id} dish={dish} /> : null}
      {shown?.state === "waiting" ? <p className="auth-hint">{t("photo.waiting")}</p> : null}
      {shown?.state === "changes_requested" ? (
        <div role="note" className="menu-review-comment">
          <strong>{t("photo.changes_requested")}</strong>
          {shown.comment ? <p>{shown.comment}</p> : null}
        </div>
      ) : null}
      {remove ? <p className="auth-hint">{t("photo.removing")}</p> : null}
      {error ? <p className="auth-error auth-field-error">{error}</p> : null}
      <FileField
        api={api}
        rid={rid}
        target="photo"
        label={t(photo ? "photo.change" : "photo.add")}
        pick={pick}
        onPick={onPick}
      />
      {pick && api === "admin" ? (
        <FileField
          api={api}
          rid={rid}
          target="photo"
          label={t("photo.original")}
          pick={value.original}
          onPick={onOriginal}
        />
      ) : null}
      <div className="menu-actions">
        {pick ? (
          <button
            type="button"
            className="auth-link-button"
            onClick={() => onChange(NO_PHOTO_CHANGE)}
          >
            {t("photo.discard")}
          </button>
        ) : remove ? (
          <button
            type="button"
            className="auth-link-button"
            onClick={() => onChange(NO_PHOTO_CHANGE)}
          >
            {t("photo.undo")}
          </button>
        ) : photo ? (
          <button
            type="button"
            className="auth-link-button"
            onClick={() => onChange({ ...NO_PHOTO_CHANGE, remove: true })}
          >
            {t("photo.remove")}
          </button>
        ) : null}
      </div>
    </fieldset>
  );
}
