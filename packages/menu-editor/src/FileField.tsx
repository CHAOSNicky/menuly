import { useCallback, useEffect, useId, useRef } from "react";
import type { Dispatch, SetStateAction } from "react";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MenuApiKind } from "./menuApi";
import { PICTURE_TYPES, uploadErrorKey, uploadFile } from "./uploads";
import type { UploadTarget } from "./uploads";

// A picked file and where its upload stands. `id` tells one pick from another.
export interface Pick {
  id: number;
  file: File;
  status: "uploading" | "checking" | "ready" | "failed";
  slow?: boolean;
  asset?: string;
  // Why it failed.
  code?: string;
}

export const uploading = (pick: Pick | null) =>
  pick !== null && (pick.status === "uploading" || pick.status === "checking");

let picks = 0;

// One picture to upload as it is picked: the file input, where the upload stands, and
// after a failure the same file to try again. The form holds the pick.
export function FileField({
  api,
  rid,
  target,
  label,
  pick,
  onPick,
}: {
  api: MenuApiKind;
  rid: string;
  target: Exclude<UploadTarget, "menu">;
  label: string;
  pick: Pick | null;
  onPick: Dispatch<SetStateAction<Pick | null>>;
}) {
  const t = useT();
  const { client } = useAuth();
  const id = useId();
  const latest = useRef(0);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  // A dropped file is not asked about any more.
  useEffect(() => {
    if (pick === null) latest.current = 0;
  }, [pick]);

  const start = useCallback(
    async (file: File) => {
      const mine = ++picks;
      latest.current = mine;
      const update = (change: Partial<Pick>) =>
        onPick((now) => (now?.id === mine ? { ...now, ...change } : now));
      onPick({ id: mine, file, status: "uploading" });
      const result = await uploadFile(client, target, api, rid, file, {
        checking: () => update({ status: "checking" }),
        slow: () => update({ slow: true }),
        stopped: () => !alive.current || latest.current !== mine,
      });
      if (result.ok) update({ status: "ready", asset: result.asset });
      else update({ status: "failed", code: result.code });
    },
    [client, target, api, rid, onPick],
  );

  return (
    <div className="auth-field menu-file">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        type="file"
        accept={PICTURE_TYPES}
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) void start(file);
        }}
      />
      {pick ? (
        <>
          <p className="auth-hint menu-file-name">{pick.file.name}</p>
          <p role="status" className="auth-hint">
            {pick.status === "uploading" ? t("upload.uploading") : null}
            {pick.status === "checking"
              ? t(pick.slow ? "upload.still_checking" : "upload.checking")
              : null}
          </p>
          {pick.status === "failed" ? (
            <>
              <p role="alert" className="auth-error">
                {t(uploadErrorKey(pick.code ?? ""))}
              </p>
              <button
                type="button"
                className="auth-link-button"
                onClick={() => void start(pick.file)}
              >
                {t("upload.try_again")}
              </button>
            </>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
