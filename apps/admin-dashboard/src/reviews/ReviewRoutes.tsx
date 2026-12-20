import { useCallback, useState } from "react";
import { Link, useParams } from "react-router";
import { ReviewList, ReviewScreen, approvalsApi } from "@menuly/approvals";
import type { ReviewRequest } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { Queue } from "./Queue";
import { RequestBuilder } from "./RequestBuilder";
import { cancelReview } from "./reviewsApi";

export function ReviewQueueRoute() {
  return <Queue />;
}

export function RestaurantReviewsRoute() {
  const t = useT();
  const { rid = "" } = useParams();
  return (
    <>
      <p>
        <Link to={`/restaurants/${rid}`}>{t("admin.detail.back_to_restaurant")}</Link>
      </p>
      <h1>{t("reviews.restaurant.title")}</h1>
      <p>
        <Link to={`/restaurants/${rid}/reviews/new`}>{t("reviews.new")}</Link>
      </p>
      <ReviewList
        key={rid}
        api="admin"
        rid={rid}
        reviewPath={(id) => `/restaurants/${rid}/reviews/${id}`}
      />
    </>
  );
}

export function NewReviewRoute() {
  const { rid = "" } = useParams();
  return <RequestBuilder key={rid} rid={rid} />;
}

// One request: a draft opens in the builder; a sent or closed one shows its targets with the
// on-behalf decisions, and a draft or sent one can be cancelled.
export function ReviewRoute() {
  const { rid = "", id = "" } = useParams();
  return <OpenReview key={`${rid}-${id}`} rid={rid} id={id} />;
}

function OpenReview({ rid, id }: { rid: string; id: string }) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(() => approvalsApi(client, "admin", rid).get(id), [client, rid, id]);
  const { state, reload, retry } = useLoad(fetcher);

  if (state.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (state.status === "error") {
    return (
      <>
        <LoadError message="review.load_failed" onRetry={retry} />
        <Link to={`/restaurants/${rid}/reviews`}>{t("review.back")}</Link>
      </>
    );
  }
  return <Request rid={rid} id={id} first={state.data} reread={reload} />;
}

// The request as the screen last read it: a decision raises its version and can close it, so the
// state and the version of Cancel come from ReviewScreen's reads. `epoch` makes the screen read
// again after a cancel or a stale cancel.
function Request({
  rid,
  id,
  first,
  reread,
}: {
  rid: string;
  id: string;
  first: ReviewRequest;
  reread: () => void;
}) {
  const [latest, setLatest] = useState<ReviewRequest | null>(null);
  const [epoch, setEpoch] = useState(0);
  const request = latest ?? first;
  const t = useT();
  const changed = () => {
    setLatest(null);
    setEpoch((n) => n + 1);
    reread();
  };
  if (request.state === "draft") {
    return (
      <>
        <RequestBuilder rid={rid} request={request} onStale={changed} />
        <CancelRequest rid={rid} id={id} version={request.version} onChanged={changed} />
      </>
    );
  }
  return (
    <>
      <ReviewScreen
        key={epoch}
        api="admin"
        rid={rid}
        id={id}
        backTo={`/restaurants/${rid}/reviews`}
        onLoaded={setLatest}
      />
      {request.state === "sent_to_owner" ? (
        <CancelRequest rid={rid} id={id} version={request.version} onChanged={changed} />
      ) : null}
      {request.state === "cancelled" ? <p role="status">{t("reviews.cancel.done")}</p> : null}
    </>
  );
}

// Cancel asks first; the request's version guards it (a stale version reads the request again).
function CancelRequest({
  rid,
  id,
  version,
  onChanged,
}: {
  rid: string;
  id: string;
  version: number;
  onChanged: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<
    "reviews.builder.error.version_conflict" | "auth.error.generic" | null
  >(null);

  async function confirm() {
    setBusy(true);
    setError(null);
    try {
      const result = await cancelReview(client, rid, id, version);
      if (result.ok) {
        setAsking(false);
        onChanged();
      } else {
        setError(
          result.code === "version_conflict" || result.code === "review_state"
            ? "reviews.builder.error.version_conflict"
            : "auth.error.generic",
        );
        if (result.status === 409) {
          setAsking(false);
          onChanged();
        }
      }
    } catch {
      setError("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="review-cancel">
      {error ? (
        <p role="alert" className="auth-error">
          {t(error)}
        </p>
      ) : null}
      {asking ? (
        <div className="shell-confirm">
          <span>{t("reviews.cancel.confirm")}</span>
          <button
            type="button"
            className="auth-primary"
            disabled={busy}
            onClick={() => void confirm()}
          >
            {t("reviews.cancel.yes")}
          </button>
          <button
            type="button"
            className="auth-link-button"
            disabled={busy}
            onClick={() => setAsking(false)}
          >
            {t("reviews.cancel.keep")}
          </button>
        </div>
      ) : (
        <button type="button" className="auth-link-button" onClick={() => setAsking(true)}>
          {t("reviews.cancel")}
        </button>
      )}
    </section>
  );
}
