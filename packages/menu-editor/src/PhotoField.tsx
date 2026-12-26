import { useCallback, useRef } from "react";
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
export const NOT_A_PICTURE = new Set(["heic_not_supported", "wrong_type"]);

// The photo of a dish's page: the picture, and adding, changing or removing it.
export function PhotoField({
  api,
  rid,
  dish,
  photo,
  value,
  onChange,
  error,
  originalError,
  conflict = false,
}: {
  api: MenuApiKind;
  rid: string;
  // The dish's name, for the picture's text.
  dish: string;
  photo: MenuPhoto | null;
  value: PhotoValue;
  onChange: Dispatch<SetStateAction<PhotoValue>>;
  error?: string | null;
  originalError?: string | null;
  // Someone else changed the dish's photo: theirs stays in sight beside a picked one.
  conflict?: boolean;
}) {
  const t = useT();
  const { pick, remove } = value;
  const input = useRef<HTMLInputElement>(null);
  const originalInput = useRef<HTMLInputElement>(null);
  // A button that goes away leaves the focus at the file input.
  const choose = (next: PhotoValue) => {
    input.current?.focus();
    onChange(next);
  };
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
  const shown = !remove && (!pick || conflict) ? photo : null;
  const preview = pick && !NOT_A_PICTURE.has(pick.code ?? "") ? pick : null;
  const beside = Boolean(shown && preview);

  return (
    <fieldset className="menu-photo-field">
      <legend>{t("photo.title")}</legend>
      <div className="menu-photos">
        {preview ? (
          <figure>
            <FilePicture file={preview.file} dish={dish} />
            {beside ? <figcaption>{t("photo.yours")}</figcaption> : null}
          </figure>
        ) : null}
        {shown ? (
          <figure>
            <PhotoPicture api={api} rid={rid} versionId={shown.id} dish={dish} />
            {beside ? <figcaption>{t("photo.theirs")}</figcaption> : null}
          </figure>
        ) : null}
      </div>
      {shown?.state === "waiting" ? <p className="auth-hint">{t("photo.waiting")}</p> : null}
      {shown?.state === "changes_requested" ? (
        <div role="note" className="menu-review-comment">
          <strong>{t("photo.changes_requested")}</strong>
          {shown.comment ? <p>{shown.comment}</p> : null}
        </div>
      ) : null}
      {remove ? <p className="auth-hint">{t("photo.removing")}</p> : null}
      <FileField
        api={api}
        rid={rid}
        target="photo"
        label={t(photo ? "photo.change" : "photo.add")}
        pick={pick}
        onPick={onPick}
        error={error ?? null}
        inputRef={input}
      />
      {pick && api === "admin" ? (
        <>
          <FileField
            api={api}
            rid={rid}
            target="photo"
            label={t("photo.original")}
            pick={value.original}
            onPick={onOriginal}
            error={originalError ?? null}
            inputRef={originalInput}
          />
          {value.original ? (
            <button
              type="button"
              className="auth-link-button"
              onClick={() => {
                originalInput.current?.focus();
                onOriginal(null);
              }}
            >
              {t("photo.discard_original")}
            </button>
          ) : null}
        </>
      ) : null}
      {/* A key each: a second click never lands on the button that takes its place. */}
      <div className="menu-actions">
        {pick ? (
          <button
            key="discard"
            type="button"
            className="auth-link-button"
            onClick={() => choose(NO_PHOTO_CHANGE)}
          >
            {t("photo.discard")}
          </button>
        ) : remove ? (
          <button
            key="undo"
            type="button"
            className="auth-link-button"
            onClick={() => choose(NO_PHOTO_CHANGE)}
          >
            {t("photo.undo")}
          </button>
        ) : photo ? (
          <button
            key="remove"
            type="button"
            className="auth-link-button"
            onClick={(e) => {
              // The second click of a double click on the button before it.
              if (e.detail > 1) return;
              choose({ ...NO_PHOTO_CHANGE, remove: true });
            }}
          >
            {t("photo.remove")}
          </button>
        ) : null}
      </div>
    </fieldset>
  );
}
