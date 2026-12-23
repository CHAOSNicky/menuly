-- name: OnboardingStateShared :one
-- The restaurant row, locked first (lock order) until the transaction ends, so
-- that an approval and a change of the team never pass each other.
SELECT status, onboarding_approved_at FROM restaurants WHERE id = @id FOR SHARE;

-- name: OnboardingStateForUpdate :one
-- As OnboardingStateShared, for a change that also updates the restaurant row:
-- the stronger lock at once, so two of them cannot deadlock.
SELECT status, onboarding_approved_at FROM restaurants WHERE id = @id FOR UPDATE;

-- name: OnboardingState :one
SELECT status, onboarding_approved_at FROM restaurants WHERE id = @id;

-- name: OnboardingApprovalOpen :one
SELECT EXISTS (SELECT 1 FROM review_requests
  WHERE restaurant_id = @restaurant_id AND kind = 'onboarding' AND state IN ('draft','sent_to_owner'));

-- name: OnboardingStanding :one
-- The restaurant's status with whether its approval waits, in one read.
SELECT r.status, r.onboarding_approved_at,
       EXISTS (SELECT 1 FROM review_requests q
         WHERE q.restaurant_id = r.id AND q.kind = 'onboarding' AND q.state IN ('draft','sent_to_owner')) AS waiting
FROM restaurants r WHERE r.id = @id;

-- name: OwnChangeRequest :one
-- Whether the request belongs to the restaurant and the person and was
-- recorded after since.
SELECT EXISTS (SELECT 1 FROM change_requests
  WHERE restaurant_id = @restaurant_id AND id = @id AND recorded_by = @recorded_by AND recorded_at > @since);

-- name: InsertChangeRequest :exec
INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
VALUES (@id, @restaurant_id, @asked_by, @asked_via, @asked_at, @note::text, @recorded_by, @recorded_at);

-- name: RecentChangeRequests :many
SELECT id, asked_by, asked_via, asked_at, coalesce(note, '')::text AS note, recorded_at
FROM change_requests
WHERE restaurant_id = @restaurant_id AND recorded_by = @recorded_by AND recorded_at > @since
ORDER BY recorded_at DESC, id DESC
LIMIT 20;

-- name: InsertTeamChange :exec
INSERT INTO team_changes (id, restaurant_id, change_request_id, event_id, kind, subject_type, subject_id, detail, made_by, made_at)
VALUES (@id, @restaurant_id, @change_request_id, @event_id, @kind, @subject_type, @subject_id, @detail, @made_by, @made_at);
