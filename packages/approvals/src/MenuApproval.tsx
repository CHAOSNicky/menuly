import { useCallback, useEffect, useId, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import type { components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { outcome, PhotoPicture, useReadOnly } from "@menuly/dashboard-shell";
import { BrandingSection } from "./BrandingSection";
import { formatIst, formatRupees } from "./format";
import { DETAIL_ROWS, detailValue } from "./dishDetails";

type Approval = components["schemas"]["OnboardingApproval"];
type Dish = components["schemas"]["OnboardingDish"];
type Translation = components["schemas"]["OnboardingTranslation"];

type Load =
  | { status: "loading" }
  | { status: "error" }
  | { status: "none" }
  | { status: "ready"; approval: Approval; read: number };

const MAX_COMMENT = 1000;

// The whole menu that waits for the restaurant's first approval (D-162): every dish with its
// prices, text and translations, the diet and allergen details apart, then Approve, or
// comments that send it back. The route needs `content.approve`.
export function MenuApproval({
  rid,
  itemPath,
  published,
}: {
  rid: string;
  itemPath: (iid: string) => string;
  // Shown under the answer to an approval: where the menu stands now.
  published?: ReactNode;
}) {
  const t = useT();
  const { client } = useAuth();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [done, setDone] = useState<MessageKey | null>(null);
  const [changed, setChanged] = useState<MessageKey | null>(null);

  useEffect(() => {
    let live = true;
    client
      .GET("/api/restaurants/{rid}/onboarding-approvals/current", { params: { path: { rid } } })
      .then(outcome)
      .then(
        (result) => {
          if (!live) return;
          if (result.ok && result.data) {
            const approval = result.data;
            setLoad({ status: "ready", approval, read: tick });
          } else setLoad({ status: result.status === 404 ? "none" : "error" });
        },
        () => {
          if (live) setLoad({ status: "error" });
        },
      );
    return () => {
      live = false;
    };
  }, [client, rid, tick]);

  const reread = useCallback((message: MessageKey) => {
    setChanged(message);
    setTick((n) => n + 1);
  }, []);

  if (done) {
    return (
      <>
        <p role="status" className="shell-ok">
          {t(done)}
        </p>
        {done === "menu_approval.approved" ? published : null}
      </>
    );
  }
  return (
    <>
      {changed ? (
        <p role="alert" className="auth-error">
          {t(changed)}
        </p>
      ) : null}
      {load.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {load.status === "none" ? <p>{t("menu_approval.none")}</p> : null}
      {load.status === "error" ? (
        <>
          <p role="alert" className="auth-error">
            {t("menu_approval.load_failed")}
          </p>
          <button
            type="button"
            className="auth-link-button"
            onClick={() => {
              setLoad({ status: "loading" });
              setTick((n) => n + 1);
            }}
          >
            {t("common.retry")}
          </button>
        </>
      ) : null}
      {load.status === "ready" ? (
        // A new read starts the ticks and comments again: they were about the old menu.
        <Menu
          key={load.read}
          rid={rid}
          approval={load.approval}
          itemPath={itemPath}
          onDone={setDone}
          onChanged={reread}
        />
      ) : null}
    </>
  );
}

function Menu({
  rid,
  approval,
  itemPath,
  onDone,
  onChanged,
}: {
  rid: string;
  approval: Approval;
  itemPath: (iid: string) => string;
  onDone: (message: MessageKey) => void;
  onChanged: (message: MessageKey) => void;
}) {
  const t = useT();
  const { client, state } = useAuth();
  const readOnly = useReadOnly();
  const capabilities =
    state.status === "signed_in"
      ? (state.session.memberships.find((m) => m.restaurant_id === rid)?.capabilities ?? [])
      : [];
  const mayConfirm = capabilities.includes("content.dietary_attributes.set");
  const mayConfirmPhotos =
    capabilities.includes("photos.approve") && capabilities.includes("photos.rights.confirm");
  const [ticked, setTicked] = useState<Record<string, boolean>>({});
  const [comments, setComments] = useState<Record<string, string>>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const [photosTicked, setPhotosTicked] = useState(false);
  // How often Approve was pressed without the tick on the photos; 0 when it is not missing.
  const [tickMissing, setTickMissing] = useState(0);
  const photosTick = useRef<HTMLInputElement>(null);
  const tickErrorId = useId();

  useEffect(() => {
    if (tickMissing > 0) photosTick.current?.focus();
  }, [tickMissing]);

  const dishes = approval.categories.flatMap((c) => c.dishes);
  const dishNames = new Map(dishes.map((d) => [d.id, d.revision.content.name_en]));
  const waiting = dishes.filter((d) => d.revision.dietary_state === "needed");
  const unconfirmed = waiting.filter((d) => !ticked[d.revision.revision_id]).length;
  const path = { rid, id: approval.id };
  // The tick is asked for a photo that waits in this request.
  const photosWait = mayConfirmPhotos && dishes.some((d) => d.photo?.target_id);
  // The same tick covers a logo or cover that waits in it.
  const look = approval.branding;
  const picturesWait = mayConfirmPhotos && !!look?.target_id && !!(look.logo ?? look.cover);
  const tickAsked = !readOnly && (photosWait || picturesWait);
  const tickLabel: MessageKey =
    photosWait && picturesWait
      ? "menu_approval.photos_and_pictures_tick"
      : picturesWait
        ? "menu_approval.pictures_tick"
        : "menu_approval.photos_tick";

  async function send(
    call: () => Promise<{ ok: boolean; status: number; code: string | undefined }>,
    done: MessageKey,
  ) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await call();
      if (result.ok) onDone(done);
      else if (result.code === "content_changed") onChanged("menu_approval.changed");
      else if (result.code === "draft_save_again") {
        setProblem("menu_approval.error.draft_save_again");
      } else if (result.code === "menu_empty") {
        setProblem("menu_approval.error.menu_empty");
      } else if (result.code === "review_closed" || result.code === "onboarding_ended") {
        onChanged("menu_approval.closed");
      } else setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  const approve = () => {
    if (tickAsked && !photosTicked) {
      setProblem(null);
      setTickMissing((n) => n + 1);
      return;
    }
    void send(
      async () =>
        outcome(
          await client.POST("/api/restaurants/{rid}/onboarding-approvals/{id}/approve", {
            params: { path },
            body: {
              menu_sha256: approval.menu_sha256,
              dietary: waiting
                .filter((d) => ticked[d.revision.revision_id])
                .map((d) => ({
                  revision_id: d.revision.revision_id,
                  content_sha256: d.revision.content_sha256,
                })),
              ...(tickAsked ? { photos_confirmed: true } : {}),
            },
          }),
        ),
      "menu_approval.approved",
    );
  };

  function askForChanges() {
    // The tick is only for Approve.
    setTickMissing(0);
    const list = Object.entries(comments)
      .map(([target_id, comment]) => ({ target_id, comment: comment.trim() }))
      .filter((c) => c.comment !== "");
    if (list.length === 0) {
      setProblem("menu_approval.comment_needed");
      return;
    }
    if (list.some((c) => c.comment.length > MAX_COMMENT)) {
      setProblem("item.error.comment_invalid");
      return;
    }
    void send(
      async () =>
        outcome(
          await client.POST("/api/restaurants/{rid}/onboarding-approvals/{id}/request-changes", {
            params: { path },
            body: { comments: list },
          }),
        ),
      "menu_approval.sent_back",
    );
  }

  const comment = (target: string | null, name: string, photo = false) =>
    target === null || readOnly ? null : (
      <CommentBox
        name={name}
        photo={photo}
        value={comments[target]}
        onChange={(value) => setComments((c) => ({ ...c, [target]: value }))}
      />
    );

  const translations = (list: Translation[], name: string) =>
    list.map((tr) => (
      <div key={tr.id} className="approval-translation">
        <span className="menu-badge">{t(`language.name.${tr.locale}`)}</span>{" "}
        <span lang={tr.locale}>{tr.text.name}</span>
        {tr.text.description ? <p lang={tr.locale}>{tr.text.description}</p> : null}
        {tr.text.portion ? <p lang={tr.locale}>{tr.text.portion}</p> : null}
        {tr.text.ingredients.length > 0 ? (
          <p lang={tr.locale}>{tr.text.ingredients.join(", ")}</p>
        ) : null}
        {comment(tr.target_id, `${name} (${t(`language.name.${tr.locale}`)})`)}
      </div>
    ));

  return (
    <>
      {readOnly ? null : <p>{t("menu_approval.intro")}</p>}
      <p>
        {t(`notices.value.${approval.tax_display}`)}
        {". "}
        {t("menu_approval.sold_out", {
          rule: t(`notices.value.${approval.unavailable_default}`),
        })}
      </p>
      {look ? (
        <BrandingSection
          rid={rid}
          branding={look}
          translations={translations(look.translations, look.display_name)}
          comment={comment(look.target_id, look.display_name)}
        />
      ) : null}
      {approval.categories.map((category) => (
        <section key={category.id} className="menu-category">
          <h2>{category.name}</h2>
          {category.visibility === "hidden" ? <Hidden /> : null}
          {translations(category.translations, category.name)}
          <ul className="review-list">
            {category.dishes.map((dish) => (
              <DishRow
                key={dish.id}
                dishName={(id) => dishNames.get(id)}
                dish={dish}
                itemPath={itemPath}
                readOnly={readOnly}
                ticked={ticked[dish.revision.revision_id] ?? false}
                onTick={
                  mayConfirm && !readOnly
                    ? (on) => setTicked((x) => ({ ...x, [dish.revision.revision_id]: on }))
                    : undefined
                }
                comment={comment(dish.revision.target_id, dish.revision.content.name_en)}
                translations={translations(dish.translations, dish.revision.content.name_en)}
                photo={
                  dish.photo ? (
                    <div className="approval-photo">
                      <PhotoPicture
                        api="restaurant"
                        rid={rid}
                        versionId={dish.photo.id}
                        dish={dish.revision.content.name_en}
                        lazy
                      />
                      {comment(dish.photo.target_id, dish.revision.content.name_en, true)}
                    </div>
                  ) : null
                }
              />
            ))}
          </ul>
        </section>
      ))}
      {approval.labels.map((l) => (
        <section key={l.label} className="menu-category">
          <h2>{l.label}</h2>
          {translations(l.translations, l.label)}
        </section>
      ))}
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {unconfirmed > 0 && !readOnly ? (
        <p>{t("menu_approval.unconfirmed", { n: String(unconfirmed) })}</p>
      ) : null}
      {tickAsked ? (
        <div className="approval-photo-tick">
          <label className="menu-choice">
            <input
              ref={photosTick}
              type="checkbox"
              aria-invalid={tickMissing > 0 ? true : undefined}
              aria-describedby={tickMissing > 0 ? tickErrorId : undefined}
              checked={photosTicked}
              onChange={(e) => {
                setPhotosTicked(e.target.checked);
                setTickMissing(0);
              }}
            />
            {t(tickLabel)}
          </label>
          {tickMissing > 0 ? (
            <p id={tickErrorId} className="auth-error auth-field-error">
              {t("menu_approval.photos_tick_needed")}
            </p>
          ) : null}
        </div>
      ) : null}
      {readOnly ? null : (
        <div className="menu-actions">
          <button type="button" className="auth-primary" disabled={busy} onClick={approve}>
            {t("menu_approval.approve")}
          </button>
          <button
            type="button"
            className="auth-link-button"
            disabled={busy}
            onClick={askForChanges}
          >
            {t("menu_approval.changes")}
          </button>
        </div>
      )}
    </>
  );
}

function Hidden() {
  const t = useT();
  return (
    <p>
      <span className="menu-badge">{t("notices.value.hidden")}</span>
    </p>
  );
}

function DishRow({
  dish,
  itemPath,
  readOnly,
  ticked,
  onTick,
  comment,
  translations,
  photo,
  dishName,
}: {
  dish: Dish;
  dishName: (id: string) => string | undefined;
  itemPath: (iid: string) => string;
  readOnly: boolean;
  ticked: boolean;
  onTick: ((on: boolean) => void) | undefined;
  comment: ReactNode;
  translations: ReactNode;
  photo: ReactNode;
}) {
  const t = useT();
  const { locale } = useLocale();
  const c = dish.revision.content;
  const sizeOf = (p: Dish["prices"][number]) =>
    p.label_code ? t(`label.${p.label_code}` as MessageKey) : (p.label_custom ?? "");
  const name = c.name_en;
  const extras = DETAIL_ROWS.flatMap((row) => {
    const value = detailValue(row, c, t, dishName);
    return value === null ? [] : [`${t(`review.field.${row}` as MessageKey)}: ${value}`];
  });
  const details = [
    c.dietary_class ? t(`dietary.${c.dietary_class}` as MessageKey) : null,
    c.jain_friendly ? t("item.jain") : null,
    c.vegan ? t("item.vegan") : null,
    c.allergen_state === "contains"
      ? c.allergen_codes.map((code) => t(`allergen.${code}` as MessageKey)).join(", ")
      : t(`allergen.state.${c.allergen_state}` as MessageKey),
  ].filter(Boolean);
  return (
    <li className="review-list-item">
      <h3>{name}</h3>
      {dish.visibility === "hidden" ? <Hidden /> : null}
      {dish.availability === "unavailable" ? (
        <p>
          <span className="menu-badge">{t("notices.value.unavailable")}</span>
        </p>
      ) : null}
      {dish.unavailable_display ? (
        <p>
          {t("menu_approval.sold_out", { rule: t(`notices.value.${dish.unavailable_display}`) })}
        </p>
      ) : null}
      {photo}
      {c.description_en ? <p>{c.description_en}</p> : null}
      {c.portion_en ? <p>{c.portion_en}</p> : null}
      {c.ingredients_en.length > 0 ? (
        <p>{t("menu_approval.ingredients", { list: c.ingredients_en.join(", ") })}</p>
      ) : null}
      {extras.length > 0 ? <p>{extras.join(" · ")}</p> : null}
      <ul className="approval-prices">
        {dish.price_mode === "on_request" ? <li>{t("menu_approval.price_on_request")}</li> : null}
        {dish.prices.map((p) => {
          const label = sizeOf(p);
          return <li key={p.id}>{`${label ? `${label} ` : ""}${formatRupees(p.amount_paise)}`}</li>;
        })}
        {c.offers.map((o) => {
          const entry = dish.prices.find((p) => p.id === o.price_entry_id);
          const price = `${entry ? sizeOf(entry) : ""} ${formatRupees(o.amount_paise)}`.trim();
          return <li key={o.price_entry_id}>{t("menu_approval.offer", { price })}</li>;
        })}
      </ul>
      {c.offer_valid_from ? (
        <p>
          {t("menu_approval.offer_from", { date: formatIst(c.offer_valid_from, locale, true) })}
        </p>
      ) : null}
      {c.offer_valid_to ? (
        <p>{t("menu_approval.offer_until", { date: formatIst(c.offer_valid_to, locale, true) })}</p>
      ) : null}
      {translations}
      {dish.revision.dietary_state === "none" ? null : (
        <fieldset className="approval-details">
          <legend>{t("menu_approval.details")}</legend>
          <p>{details.join(" · ")}</p>
          {dish.revision.dietary_state === "needed" && onTick ? (
            <label className="menu-choice">
              <input type="checkbox" checked={ticked} onChange={(e) => onTick(e.target.checked)} />
              {t("menu_approval.tick", { name })}
            </label>
          ) : null}
        </fieldset>
      )}
      {comment}
      {readOnly ? null : <Link to={itemPath(dish.id)}>{t("menu_approval.correct", { name })}</Link>}
    </li>
  );
}

// A comment is opened only where one is wanted: a long menu stays short on a phone.
function CommentBox({
  name,
  photo,
  value,
  onChange,
}: {
  name: string;
  // The comment is on the dish's photo.
  photo: boolean;
  value: string | undefined;
  onChange: (value: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <button type="button" className="auth-link-button" onClick={() => setOpen(true)}>
        {t(photo ? "menu_approval.add_photo_comment" : "menu_approval.add_comment", { name })}
      </button>
    );
  }
  return (
    <label className="auth-field approval-comment">
      {t(photo ? "menu_approval.photo_comment" : "menu_approval.comment", { name })}
      <textarea rows={2} value={value ?? ""} onChange={(e) => onChange(e.target.value)} />
    </label>
  );
}
