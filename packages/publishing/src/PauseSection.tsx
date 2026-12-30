import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { Subscription } from "./publishingApi";
import { teamApi } from "./publishingApi";
import { ReasonForm } from "./ReasonForm";
import { Said } from "./Said";
import { useAct } from "./useAct";

// Menuly's own pause of a menu (D-198): diners see the paused page until Menuly resumes.
export function PauseSection({
  rid,
  subscription,
  mayPause,
  mayResume,
  onChanged,
}: {
  rid: string;
  subscription: Subscription;
  mayPause: boolean;
  mayResume: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const { busy, problem, done, act, setProblem } = useAct(onChanged);
  const paused = subscription.paused_by_menuly;
  // The automatic pause, once it has taken effect, stays after Menuly's own is over.
  const ended = subscription.access_ends_on !== null;
  // Menuly's pause is shown to everyone who may read it.
  if (!paused && !mayPause) return null;
  return (
    <section aria-labelledby="pause-heading">
      <h2 id="pause-heading">{t("publishing.standing.pause_title")}</h2>
      <Said done={done} problem={problem} />
      {ended ? <p>{t("publishing.standing.still_paused")}</p> : null}
      {subscription.state === "not_started" ? (
        <p>{t("publishing.standing.not_live")}</p>
      ) : paused ? (
        <>
          <p>{t("publishing.standing.paused_by_menuly")}</p>
          {mayResume ? (
            <button
              type="button"
              className="auth-primary"
              disabled={busy}
              onClick={() =>
                void act(
                  () => teamApi(client, rid).resume(),
                  "publishing.standing.resumed_done",
                  "auth.error.generic",
                )
              }
            >
              {t("publishing.standing.resume")}
            </button>
          ) : null}
        </>
      ) : (
        <ReasonForm
          submit={t("publishing.standing.pause")}
          busy={busy}
          onSubmit={(reason) => {
            if (reason === "") {
              setProblem("publishing.standing.error.reason");
              return;
            }
            void act(
              () => teamApi(client, rid).pause(reason),
              "publishing.standing.paused_done",
              "publishing.standing.error.reason",
            );
          }}
        />
      )}
    </section>
  );
}
