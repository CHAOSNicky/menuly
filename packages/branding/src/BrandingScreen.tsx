import { useCallback, useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey, Vars } from "@menuly/i18n";
import { Field, useAuth } from "@menuly/auth-ui";
import { useLeaveGuard } from "@menuly/dashboard-shell";
import { FileField, uploading, useChangeRequest } from "@menuly/menu-editor";
import type { ChangeRequestState, MenuApiKind, Pick } from "@menuly/menu-editor";
import { mainColourReads, palette } from "@menuly/menu-render";
import { brandingApi, brandingBase } from "./brandingApi";
import type { Branding, BrandingSave } from "./brandingApi";
import { ColourField, isColour } from "./ColourField";
import { DesignPicker } from "./DesignPicker";
import { PreviewFrame } from "./PreviewScreen";
import { previewView, templateOf } from "./previewView";
import type { BrandingForm, MenuPreview } from "./previewView";
import { useLoad } from "./useLoad";
import "./branding.css";

// What the page says after a Save.
type Notice = { key: MessageKey; conflict?: boolean } | null;

type FieldName = keyof BrandingForm | "confirmed";

// What is wrong with each field; undefined once the field was changed again.
type Refused = Partial<Record<FieldName, MessageKey | undefined>>;

// The server's code for a field, as a message.
function messageOf(field: string, code: string): MessageKey {
  if (field === "google_rating") {
    return code === "required" ? "branding.error.rating_required" : "branding.error.rating_invalid";
  }
  if (field === "google_reviews") {
    return code === "required"
      ? "branding.error.reviews_required"
      : "branding.error.reviews_invalid";
  }
  if (field === "confirmed") return "branding.error.confirm";
  if (code === "name_required") return "branding.error.name_required";
  if (code === "too_long") return "branding.error.too_long";
  if (code === "control_character") return "branding.error.control_character";
  if (code === "colour_invalid") return "branding.error.colour_invalid";
  if (code === "colour_too_close") return "branding.error.colour_too_close";
  if (code === "not_ready") return "branding.error.not_ready";
  return "auth.error.generic";
}

function formOfVersion(branding: Branding): BrandingForm {
  const version = branding.version;
  return {
    display_name: version?.display_name ?? branding.display_name,
    slogan: version?.slogan ?? "",
    description: version?.description ?? "",
    template: templateOf(version?.template ?? "ember"),
    main_colour: version?.main_colour ?? "",
    accent_colour: version?.accent_colour ?? "",
    effects: version?.effects ?? true,
    logo: version?.logo ?? null,
    cover: version?.cover ?? null,
    google_rating: version?.google_rating ?? "",
    google_reviews: version?.google_reviews ? String(version.google_reviews) : "",
  };
}

// The restaurant's name, words, look and pictures, with the menu drawn beside them as they
// are typed. An Owner's or Manager's Save is live at once; the team's waits for the
// restaurant's approval during onboarding, and needs its recorded request after it.
export function BrandingScreen({ rid, api }: { rid: string; api: MenuApiKind }) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(async () => {
    const calls = brandingApi(client, api, rid);
    const [branding, preview] = await Promise.all([calls.read(), calls.preview()]);
    return branding.data && preview.data
      ? { branding: branding.data, preview: preview.data }
      : null;
  }, [client, api, rid]);
  const { load, reload, done } = useLoad(read);
  const [notice, setNotice] = useState<Notice>(null);
  const good = notice?.key === "branding.saved" || notice?.key === "branding.saved_waiting";
  const request = useChangeRequest(
    api,
    rid,
    load.status === "ready" ? load.value.branding.onboarding : undefined,
  );
  return (
    <div className="branding-screen">
      <h2>{t("branding.title")}</h2>
      {request.bar}
      {load.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {load.status === "error" ? (
        <>
          <p role="alert" className="auth-error">
            {t("branding.load_failed")}
          </p>
          <button type="button" className="auth-link-button" onClick={reload}>
            {t("common.retry")}
          </button>
        </>
      ) : null}
      {load.status === "ready" ? (
        <Editor
          round={done}
          rid={rid}
          api={api}
          branding={load.value.branding}
          preview={load.value.preview}
          request={request}
          notice={notice}
          onNotice={setNotice}
          reload={reload}
        />
      ) : null}
      {/* Always there, so that what appears in it is announced. */}
      <p role="status">{good ? t(notice.key) : null}</p>
    </div>
  );
}

function Editor({
  rid,
  api,
  branding,
  preview,
  request,
  round,
  notice,
  onNotice,
  reload,
}: {
  // Which read `branding` came from.
  round: number;
  rid: string;
  api: MenuApiKind;
  branding: Branding;
  preview: MenuPreview;
  request: ChangeRequestState;
  notice: Notice;
  onNotice: (notice: Notice) => void;
  reload: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const description = useId();
  const [saved, setSaved] = useState(() => formOfVersion(branding));
  const [typed, setTyped] = useState(saved);
  const [logoPick, setLogoPick] = useState<Pick | null>(null);
  const [coverPick, setCoverPick] = useState<Pick | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [refused, setRefused] = useState<Refused>({});
  const [busy, setBusy] = useState(false);
  const base = brandingBase(api, rid);
  // A new read starts the form again from what is saved. The page stays as it is, so the
  // focus and the place do too.
  const [from, setFrom] = useState(round);
  if (round !== from) {
    const next = formOfVersion(branding);
    setFrom(round);
    setSaved(next);
    setTyped(next);
    setLogoPick(null);
    setCoverPick(null);
    setConfirmed(false);
    setRefused({});
  }

  const set = <K extends keyof BrandingForm>(field: K, value: BrandingForm[K]) => {
    setTyped((now) => ({ ...now, [field]: value }));
    setRefused((now) => ({ ...now, [field]: undefined }));
    if (notice && !notice.conflict) onNotice(null);
  };
  // What a Save would send: a checked upload takes the place of the picture.
  const form: BrandingForm = {
    ...typed,
    logo: logoPick?.status === "ready" ? (logoPick.asset ?? null) : typed.logo,
    cover: coverPick?.status === "ready" ? (coverPick.asset ?? null) : typed.cover,
  };
  const isNew = (asset: string | null) =>
    asset !== null && !branding.ticked_pictures.includes(asset);
  const newPicture = isNew(form.logo) || isNew(form.cover);
  const dirty =
    JSON.stringify(form) !== JSON.stringify(saved) || logoPick !== null || coverPick !== null;
  useLeaveGuard(dirty, t("branding.leave"));

  const tooClose = isColour(form.main_colour) && !mainColourReads(form.template, form.main_colour);
  const colourError = (field: "main_colour" | "accent_colour"): MessageKey | null => {
    const value = form[field];
    if (field === "main_colour" && tooClose) return "branding.error.colour_too_close";
    return refused[field] ?? (value && !isColour(value) ? "branding.error.colour_invalid" : null);
  };
  const say = (key: MessageKey | null | undefined, vars?: Vars) => (key ? t(key, vars) : null);
  const errorOf = (field: FieldName) => say(refused[field]);

  async function save(event: FormEvent) {
    event.preventDefault();
    onNotice(null);
    const bad: Refused = {};
    if (form.display_name.trim() === "") bad.display_name = "branding.error.name_required";
    if (!/^\d*$/.test(form.google_reviews.trim())) {
      bad.google_reviews = "branding.error.reviews_invalid";
    }
    if (newPicture && !confirmed) bad.confirmed = "branding.error.confirm";
    if (logoPick?.status === "failed") bad.logo = "branding.error.upload_failed";
    if (coverPick?.status === "failed") bad.cover = "branding.error.upload_failed";
    setRefused(bad);
    if (Object.keys(bad).length > 0 || colourError("main_colour") || colourError("accent_colour")) {
      onNotice({ key: "branding.error.check" });
      return;
    }
    setBusy(true);
    try {
      const body: BrandingSave = {
        ...form,
        google_reviews: Number(form.google_reviews.trim()),
        replaces: branding.version?.id ?? null,
        confirmed: newPicture && confirmed,
      };
      const result = await brandingApi(client, api, rid, request.requestId).save(body);
      if (result.ok && result.data) {
        onNotice({
          key: result.data.state === "waiting" ? "branding.saved_waiting" : "branding.saved",
        });
        reload();
      } else if (result.code === "branding_changed") {
        onNotice({ key: "branding.conflict", conflict: true });
      } else if (result.status === 422 && result.errors) {
        setRefused(
          Object.fromEntries(
            Object.entries(result.errors).map(([field, code]) => [field, messageOf(field, code)]),
          ),
        );
        onNotice({ key: "branding.error.check" });
      } else if (result.code === "onboarding_approval_open") {
        onNotice({ key: "change_request.waiting" });
      } else if (result.code?.startsWith("change_request_")) {
        onNotice({ key: "change_request.locked" });
      } else {
        onNotice({ key: "auth.error.generic" });
      }
    } catch {
      onNotice({ key: "auth.error.generic" });
    } finally {
      setBusy(false);
    }
  }

  const version = branding.version;
  const own = palette(form.template);
  const picture = (field: "logo" | "cover", pick: Pick | null, onPick: typeof setLogoPick) => (
    <div className="branding-picture">
      {pick === null && typed[field] ? (
        <img
          src={`${base}/pictures/${typed[field]}/image?width=192`}
          alt={t(`branding.${field}.current`)}
        />
      ) : null}
      <FileField
        api={api}
        rid={rid}
        target={field}
        label={t(`branding.${field}`)}
        pick={pick}
        onPick={(next) => {
          onPick(next);
          setRefused((now) => (now[field] ? { ...now, [field]: undefined } : now));
        }}
        error={errorOf(field)}
      />
      {pick !== null || typed[field] ? (
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            onPick(null);
            set(field, null);
          }}
        >
          {t(`branding.${field}.remove`)}
        </button>
      ) : null}
    </div>
  );

  return (
    <div className="branding-layout">
      <form className="branding-form" onSubmit={(event) => void save(event)} noValidate>
        {version?.state === "waiting" ? <p className="auth-hint">{t("branding.waiting")}</p> : null}
        {version?.state === "changes_requested" ? (
          <p className="auth-error">
            {t("branding.changes_requested", { comment: version.comment ?? "" })}
          </p>
        ) : null}
        <Field
          label={t("branding.name")}
          value={form.display_name}
          onChange={(v) => set("display_name", v)}
          error={errorOf("display_name")}
          autoComplete="off"
          maxLength={120}
        />
        <Field
          label={t("branding.slogan")}
          value={form.slogan}
          onChange={(v) => set("slogan", v)}
          error={errorOf("slogan")}
          autoComplete="off"
          maxLength={60}
        />
        <div className="auth-field">
          <label htmlFor={description}>{t("branding.description")}</label>
          <textarea
            id={description}
            rows={4}
            maxLength={600}
            value={form.description}
            onChange={(e) => set("description", e.target.value)}
            aria-invalid={refused.description ? true : undefined}
          />
          {refused.description ? (
            <p className="auth-error auth-field-error">{errorOf("description")}</p>
          ) : null}
        </div>
        <DesignPicker
          templates={branding.templates}
          value={form.template}
          error={errorOf("template")}
          onChange={(v) => set("template", v)}
        />
        <ColourField
          label={t("branding.main_colour")}
          value={form.main_colour}
          own={own["--mr-main"] ?? ""}
          error={say(colourError("main_colour"), { colour: form.main_colour })}
          onChange={(v) => set("main_colour", v)}
        />
        <ColourField
          label={t("branding.accent_colour")}
          value={form.accent_colour}
          own={own["--mr-accent"] ?? ""}
          error={say(colourError("accent_colour"))}
          onChange={(v) => set("accent_colour", v)}
        />
        <label className="branding-choice">
          <input
            type="checkbox"
            checked={form.effects}
            onChange={(e) => set("effects", e.target.checked)}
          />
          <span>{t("branding.effects")}</span>
        </label>
        <Field
          label={t("branding.google_rating")}
          value={form.google_rating}
          onChange={(v) => set("google_rating", v)}
          error={errorOf("google_rating")}
          hint={t("branding.google.hint")}
          autoComplete="off"
          maxLength={3}
        />
        <Field
          label={t("branding.google_reviews")}
          value={form.google_reviews}
          onChange={(v) => set("google_reviews", v)}
          error={errorOf("google_reviews")}
          inputMode="numeric"
          autoComplete="off"
          maxLength={9}
        />
        {picture("logo", logoPick, setLogoPick)}
        {picture("cover", coverPick, setCoverPick)}
        {newPicture ? (
          <div className="auth-field">
            <label className="branding-choice">
              <input
                type="checkbox"
                checked={confirmed}
                onChange={(e) => {
                  setConfirmed(e.target.checked);
                  setRefused((now) => ({ ...now, confirmed: undefined }));
                }}
              />
              <span>{t("branding.confirm")}</span>
            </label>
            {refused.confirmed ? (
              <p className="auth-error auth-field-error">{errorOf("confirmed")}</p>
            ) : null}
          </div>
        ) : null}
        {notice && notice.key !== "branding.saved" && notice.key !== "branding.saved_waiting" ? (
          <p role="alert" className="auth-error">
            {t(notice.key)}
          </p>
        ) : null}
        {notice?.conflict ? (
          <button
            type="button"
            className="auth-link-button"
            onClick={() => {
              onNotice(null);
              reload();
            }}
          >
            {t("branding.conflict.load")}
          </button>
        ) : null}
        <button
          type="submit"
          className="auth-primary"
          disabled={busy || request.locked || uploading(logoPick) || uploading(coverPick)}
        >
          {t("branding.save")}
        </button>
      </form>
      <div>
        <p className="auth-hint">{t("branding.preview.form_hint")}</p>
        <PreviewFrame view={previewView(preview, base, form)} />
      </div>
    </div>
  );
}
