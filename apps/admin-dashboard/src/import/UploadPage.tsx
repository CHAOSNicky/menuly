import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { languagesApi } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey, Vars } from "@menuly/i18n";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { rejectionKey } from "./codes";
import { importApi, MENU_LOCALES, sendFile } from "./importApi";
import type { MenuLocale } from "./importApi";
import "./import.css";

const ACCEPT = "image/jpeg,image/png,image/webp,application/pdf";
const CHECK_MS = 1500;
// After this many the page says that it takes longer.
const CHECKS = 40;
// Half an hour: longer than every attempt of the server.
const MAX_CHECKS = 1200;
const MAX_FILES = 30;

type FileRow = {
  key: number;
  name: string;
  asset?: string;
  status: "uploading" | "checking" | "ready" | "failed";
  message?: MessageKey;
  vars?: Vars;
};
type Estimate = {
  pages: number;
  characters_from: number;
  characters_to: number;
  pages_left: number;
};

export function UploadPage() {
  const { rid = "" } = useParams();
  return <Upload key={rid} rid={rid} />;
}

function Upload({ rid }: { rid: string }) {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const navigate = useNavigate();
  const fetcher = useCallback(() => importApi(client, rid).list(), [client, rid]);
  const { state, retry } = useLoad(fetcher);
  const [files, setFiles] = useState<FileRow[]>([]);
  // The restaurant's saved menu languages (D-120); null until read.
  const [saved, setSaved] = useState<MenuLocale[] | null>(null);
  const [chosen, setChosen] = useState<MenuLocale[] | null>(null);
  const ticked: MenuLocale[] = chosen ?? saved ?? ["en"];
  const [counted, setCounted] = useState<{ asked: string; value: Estimate } | null>(null);
  // The files the server refused to start for the page limit.
  const [refused, setRefused] = useState<string | null>(null);
  const [error, setError] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const nextKey = useRef(0);
  const alive = useRef(true);
  const removed = useRef(new Set<number>());
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  // A failed read ticks English alone; the boxes can still be ticked.
  useEffect(() => {
    let current = true;
    const use = (locales: MenuLocale[]) => {
      if (current) setSaved(MENU_LOCALES.filter((l) => l === "en" || locales.includes(l)));
    };
    languagesApi(client, "admin", rid)
      .list()
      .then(
        (r) => use(r.data?.languages.filter((l) => l.enabled).map((l) => l.locale) ?? []),
        () => use([]),
      );
    return () => {
      current = false;
    };
  }, [client, rid]);

  const update = (key: number, change: Partial<FileRow>) =>
    setFiles((old) => old.map((f) => (f.key === key ? { ...f, ...change } : f)));

  // Uploads one file and waits for its check.
  async function take(file: File, key: number) {
    const api = importApi(client, rid);
    const fail = (message: MessageKey) => update(key, { status: "failed", message });
    if (/\.hei[cf]$/i.test(file.name) || /^image\/hei[cf]/.test(file.type)) {
      return fail("menuImport.error.heic_not_supported");
    }
    const asked = await api.requestUpload(file);
    if (!asked.ok || !asked.data) {
      const code = asked.errors?.["content_type"] ?? asked.errors?.["byte_size"];
      if (code === "heic_not_supported") return fail(rejectionKey(code));
      if (code === "unsupported") return fail(rejectionKey("wrong_type"));
      if (code === "too_large") return fail(rejectionKey("too_large"));
      return fail("menuImport.upload_failed");
    }
    const { asset_id: asset, url, fields } = asked.data;
    if (!(await sendFile(url, fields, file))) return fail("menuImport.upload_failed");
    if (!(await api.completeUpload(asset)).ok) return fail("menuImport.upload_failed");
    update(key, { status: "checking" });
    // The server gives every upload a result; it may wait for other files first.
    for (let i = 0; i < MAX_CHECKS; i++) {
      if (!alive.current || removed.current.has(key)) return;
      // A lost answer is asked for again; a refused one is not.
      const answer = await api.upload(asset).catch(() => null);
      if (answer && !answer.ok && answer.status < 500 && answer.status !== 429) {
        return fail("menuImport.upload_failed");
      }
      if (answer?.data?.state === "valid") {
        return update(key, {
          status: "ready",
          asset,
          message: "menuImport.file_ready",
          vars: { pages: String(answer.data.page_count ?? 1) },
        });
      }
      if (answer?.data?.state === "rejected") {
        return fail(rejectionKey(answer.data.rejection_reason ?? ""));
      }
      if (i === CHECKS) update(key, { message: "menuImport.still_checking" });
      await new Promise((resolve) => setTimeout(resolve, CHECK_MS));
    }
    fail("menuImport.upload_failed");
  }

  function add(list: FileList | null) {
    for (const file of Array.from(list ?? [])) {
      const key = ++nextKey.current;
      setFiles((old) => [...old, { key, name: file.name, status: "uploading" }]);
      take(file, key).catch(() =>
        update(key, { status: "failed", message: "menuImport.upload_failed" }),
      );
    }
  }

  const assets = files.flatMap((f) => (f.status === "ready" && f.asset ? [f.asset] : []));
  const waiting = files.some((f) => f.status === "uploading" || f.status === "checking");
  const asked = assets.join();
  // An answer counts only for the files it was asked for.
  const estimate = counted?.asked === asked ? counted.value : null;
  const tooMany = assets.length > MAX_FILES;
  const over =
    tooMany || refused === asked || (estimate !== null && estimate.pages > estimate.pages_left);
  // The files whose pages could not be counted.
  const [uncounted, setUncounted] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (asked === "" || tooMany) return;
    let current = true;
    const failed = () => {
      if (current) setUncounted(asked);
    };
    importApi(client, rid)
      .estimate(asked.split(","))
      .then((r) => {
        if (!r.ok || !r.data) return failed();
        if (current) setCounted({ asked, value: r.data });
      })
      .catch(failed);
    return () => {
      current = false;
    };
  }, [client, rid, asked, tooMany, attempt]);

  async function start() {
    setBusy(true);
    setError(null);
    try {
      const result = await importApi(client, rid).start(assets, ticked);
      if (result.ok && result.data) {
        navigate(`/restaurants/${rid}/import/${result.data.id}`);
        return;
      }
      if (result.code === "daily_page_limit") setRefused(asked);
      else setError("auth.error.generic");
    } catch {
      setError("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  const tick = (l: MenuLocale) =>
    setChosen(MENU_LOCALES.filter((x) => (x === l ? !ticked.includes(x) : ticked.includes(x))));

  return (
    <div className="import-upload">
      <p>
        <Link to={`/restaurants/${rid}`}>{t("menuImport.back")}</Link>
      </p>
      <h1>{t("menuImport.title")}</h1>
      <div className="auth-field">
        <label htmlFor="menu-files">{t("menuImport.files")}</label>
        <input
          id="menu-files"
          type="file"
          multiple
          accept={ACCEPT}
          aria-describedby="menu-files-hint"
          onChange={(e) => {
            add(e.target.files);
            e.target.value = "";
          }}
        />
        <p id="menu-files-hint" className="import-note">
          {t("menuImport.files_hint")}
        </p>
      </div>
      <ul className="import-files" aria-live="polite">
        {files.map((f) => (
          <li key={f.key}>
            <span className="import-name">{f.name}</span>
            <span className={f.status === "failed" ? "auth-error" : undefined}>
              {f.message
                ? t(f.message, f.vars)
                : t(f.status === "uploading" ? "menuImport.uploading" : "menuImport.checking")}
            </span>
            <button
              type="button"
              onClick={() => {
                removed.current.add(f.key);
                setFiles((old) => old.filter((x) => x.key !== f.key));
              }}
            >
              {t("menuImport.remove")}
            </button>
          </li>
        ))}
      </ul>
      <fieldset>
        <legend>{t("menuImport.languages")}</legend>
        {MENU_LOCALES.map((l) => (
          <label key={l} className="import-choice">
            <input
              type="checkbox"
              checked={ticked.includes(l)}
              disabled={l === "en"}
              onChange={() => tick(l)}
            />
            {t(`language.name.${l}`)}
          </label>
        ))}
        <p className="import-note">{t("menuImport.english_always")}</p>
      </fieldset>
      {estimate ? (
        <>
          <p>
            {t("menuImport.estimate", {
              pages: String(estimate.pages),
              from: String(estimate.characters_from),
              to: String(estimate.characters_to),
            })}
          </p>
          <p>{t("menuImport.pages_left", { left: String(estimate.pages_left) })}</p>
        </>
      ) : null}
      {asked !== "" && uncounted === asked && !estimate && !tooMany ? (
        <LoadError
          message="menuImport.estimate_failed"
          onRetry={() => {
            setUncounted(null);
            setAttempt((n) => n + 1);
          }}
        />
      ) : null}
      {over ? (
        <p role="alert" className="auth-error">
          {t("menuImport.limit")}{" "}
          <Link to={`/restaurants/${rid}/menu`}>{t("menuImport.type_by_hand")}</Link>
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="auth-error">
          {t(error)}
        </p>
      ) : null}
      <button
        type="button"
        disabled={busy || waiting || over || assets.length === 0 || !estimate || saved === null}
        onClick={() => void start()}
      >
        {t("menuImport.start")}
      </button>
      {state.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {state.status === "error" ? (
        <LoadError message="menuImport.load_failed" onRetry={retry} />
      ) : null}
      {state.status === "ready" && state.data.imports.length > 0 ? (
        <>
          <h2>{t("menuImport.earlier")}</h2>
          <ul>
            {state.data.imports.map((i) => (
              <li key={i.id}>
                <Link to={`/restaurants/${rid}/import/${i.id}`}>
                  {t("menuImport.open", {
                    date: new Date(i.created_at).toLocaleString(`${locale}-IN`, {
                      timeZone: "Asia/Kolkata",
                      dateStyle: "medium",
                      timeStyle: "short",
                    }),
                    pages: String(i.pages),
                  })}
                </Link>{" "}
                {t(`menuImport.state.${i.state}`)}
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </div>
  );
}
