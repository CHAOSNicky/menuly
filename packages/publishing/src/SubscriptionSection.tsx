import { useId, useRef, useState } from "react";
import type { FormEvent } from "react";
import { istToIso } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { formatDay } from "./format";
import { ConfirmPanel } from "./ConfirmPanel";
import { teamApi } from "./publishingApi";
import type { Subscription } from "./publishingApi";
import { ReasonForm } from "./ReasonForm";
import { Said } from "./Said";
import { useAct } from "./useAct";

// The trial and subscription of one restaurant for the team: the date paid until (D-39),
// that it left Menuly, and on a test restaurant the end of the trial.
export function SubscriptionSection({
  rid,
  name,
  test,
  churned,
  subscription,
  mayManage,
  onChanged,
}: {
  rid: string;
  name: string;
  test: boolean;
  churned: boolean;
  subscription: Subscription;
  mayManage: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const { busy, problem, done, act, setProblem } = useAct(onChanged);
  const api = teamApi(client, rid);
  const day = (value: string | null) =>
    value ? formatDay(value, locale) : t("publishing.standing.no_date");
  const rows: [MessageKey, string][] = [
    ["publishing.standing.state", t(`publishing.standing.state.${subscription.state}`)],
    ["publishing.standing.trial_ends", day(subscription.trial_ends_on)],
    ["publishing.standing.paid_until", day(subscription.paid_until)],
    ["publishing.standing.pauses_on", day(subscription.pauses_on)],
    ["publishing.standing.access_ends", day(subscription.access_ends_on)],
  ];
  const [paid, setPaid] = useState("");
  const [asking, setAsking] = useState<"paid" | "churn" | null>(null);
  const [reason, setReason] = useState("");
  const [end, setEnd] = useState("");
  const live = subscription.state !== "not_started";
  const paidButton = useRef<HTMLButtonElement>(null);
  const churnButton = useRef<HTMLButtonElement>(null);

  function askPaid(event: FormEvent) {
    event.preventDefault();
    if (paid === "") {
      setProblem("publishing.standing.error.date_needed");
      return;
    }
    setProblem(null);
    setAsking("paid");
  }

  function moveEnd(event: FormEvent) {
    event.preventDefault();
    const at = istToIso(end);
    if (at === null) {
      setProblem("publishing.standing.error.trial_invalid");
      return;
    }
    void act(
      () => api.moveTrialEnd(at),
      "publishing.standing.trial_moved",
      "publishing.standing.error.trial_invalid",
    );
  }

  return (
    <section aria-labelledby="subscription-heading">
      <h2 id="subscription-heading">{t("publishing.standing.title")}</h2>
      <dl className="shell-details">
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt>{t(label)}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <Said done={done} problem={problem} />
      {churned ? <p>{t("publishing.standing.churned")}</p> : null}
      {!live ? <p>{t("publishing.standing.not_live")}</p> : null}
      {mayManage && live ? (
        <>
          <form className="publishing-form" noValidate onSubmit={askPaid}>
            <label className="auth-field">
              {t("publishing.standing.paid_label")}
              <input
                type="date"
                value={paid}
                onChange={(event) => {
                  setPaid(event.target.value);
                  setAsking(null);
                }}
              />
            </label>
            <button ref={paidButton} type="submit" className="auth-primary" disabled={busy}>
              {t("publishing.standing.record")}
            </button>
          </form>
          {asking === "paid" ? (
            <Ask
              question={t("publishing.standing.confirm_paid", { date: day(paid) })}
              busy={busy}
              onNo={() => {
                setAsking(null);
                paidButton.current?.focus();
              }}
              onYes={() => {
                setAsking(null);
                void act(
                  () => api.recordPaidUntil(paid, subscription.paid_until),
                  "publishing.standing.recorded",
                  "publishing.standing.error.date_needed",
                );
              }}
            />
          ) : null}
          {test ? (
            <form className="publishing-form" noValidate onSubmit={moveEnd}>
              <label className="auth-field">
                {t("publishing.standing.trial_label")}
                <input
                  type="datetime-local"
                  value={end}
                  onChange={(event) => setEnd(event.target.value)}
                />
              </label>
              <button type="submit" className="auth-primary" disabled={busy}>
                {t("publishing.standing.trial_move")}
              </button>
            </form>
          ) : null}
          {churned ? null : (
            <section aria-labelledby="churn-heading">
              <h3 id="churn-heading">{t("publishing.standing.churn_title")}</h3>
              <p className="auth-hint">{t("publishing.standing.churn_hint")}</p>
              <ReasonForm
                submit={t("publishing.standing.churn")}
                busy={busy}
                buttonRef={churnButton}
                // The question was about the reason as it was.
                onEdit={() => setAsking(null)}
                onSubmit={(value) => {
                  if (value === "") {
                    setProblem("publishing.standing.error.reason");
                    return;
                  }
                  setProblem(null);
                  setReason(value);
                  setAsking("churn");
                }}
              />
              {asking === "churn" ? (
                <Ask
                  question={t("publishing.standing.confirm_churn", { name })}
                  busy={busy}
                  onNo={() => {
                    setAsking(null);
                    churnButton.current?.focus();
                  }}
                  onYes={() => {
                    setAsking(null);
                    void act(
                      () => api.churn(reason),
                      "publishing.standing.recorded",
                      "publishing.standing.error.reason",
                    );
                  }}
                />
              ) : null}
            </section>
          )}
        </>
      ) : null}
    </section>
  );
}

// The same words are asked before a change that is hard to take back.
function Ask({
  question,
  busy,
  onYes,
  onNo,
}: {
  question: string;
  busy: boolean;
  onYes: () => void;
  onNo: () => void;
}) {
  const t = useT();
  const id = useId();
  return (
    <ConfirmPanel labelledBy={id}>
      <p id={id}>{question}</p>
      <div className="publishing-actions">
        <button type="button" className="auth-primary" disabled={busy} onClick={onYes}>
          {t("publishing.standing.confirm")}
        </button>
        <button type="button" className="auth-link-button" disabled={busy} onClick={onNo}>
          {t("actions.cancel")}
        </button>
      </div>
    </ConfirmPanel>
  );
}
