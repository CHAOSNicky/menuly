-- name: OnboardingStateShared :one
-- The restaurant row, locked first (lock order) until the transaction ends, so
-- that an approval and a change of the team never pass each other.
SELECT status, onboarding_approved_at FROM restaurants WHERE id = @id FOR SHARE;

-- name: OnboardingStateForUpdate :one
-- As OnboardingStateShared, for a change that also updates the restaurant row:
-- the stronger lock at once, so two of them cannot deadlock. NO KEY, here and in
-- every lock of this row that does not change the slug: a row that refers to the
-- restaurant can still be inserted by a transaction this one waits for.
SELECT status, onboarding_approved_at FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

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
-- A request holds a note, a screenshot or both; an empty note is none.
INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, screenshot_asset_id,
  recorded_by, recorded_at)
VALUES (@id, @restaurant_id, @asked_by, @asked_via, @asked_at, nullif(@note::text, ''), @screenshot_asset_id,
  @recorded_by, @recorded_at);

-- name: RecentChangeRequests :many
SELECT id, asked_by, asked_via, asked_at, coalesce(note, '')::text AS note, recorded_at,
       (screenshot_asset_id IS NOT NULL)::boolean AS has_screenshot
FROM change_requests
WHERE restaurant_id = @restaurant_id AND recorded_by = @recorded_by AND recorded_at > @since
ORDER BY recorded_at DESC, id DESC
LIMIT 20;

-- name: ChangeRequestScreenshot :one
-- No row for a request without a screenshot.
SELECT screenshot_asset_id FROM change_requests
WHERE restaurant_id = @restaurant_id AND id = @id AND screenshot_asset_id IS NOT NULL;

-- name: InsertTeamChange :exec
INSERT INTO team_changes (id, restaurant_id, change_request_id, event_id, kind, subject_type, subject_id, detail, made_by, made_at)
VALUES (@id, @restaurant_id, @change_request_id, @event_id, @kind, @subject_type, @subject_id, @detail, @made_by, @made_at);

-- name: ListNotices :many
-- The changes the team made, newest first, each with what was asked for and the
-- subject's name as it is now: a dish's open version else its approved one, a
-- category's name, a price label's text.
SELECT c.id, c.kind, c.subject_type, c.subject_id, c.detail, c.made_at, r.asked_by, r.asked_via, r.asked_at,
       coalesce(CASE c.subject_type
         WHEN 'item' THEN (
           SELECT v.name_en FROM menu_items i
           JOIN menu_item_revisions v ON v.restaurant_id = i.restaurant_id AND v.id = coalesce((
             SELECT o.id FROM menu_item_revisions o
             WHERE o.restaurant_id = i.restaurant_id AND o.item_id = i.id
               AND o.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested')), i.approved_revision_id)
           WHERE i.restaurant_id = c.restaurant_id AND i.id = c.subject_id)
         WHEN 'category' THEN (
           SELECT g.name_en FROM menu_categories g WHERE g.restaurant_id = c.restaurant_id AND g.id = c.subject_id)
         WHEN 'translation' THEN (
           SELECT t.label_text FROM translations t WHERE t.restaurant_id = c.restaurant_id AND t.id = c.subject_id)
       END, '')::text AS name
FROM team_changes c
LEFT JOIN change_requests r ON r.restaurant_id = c.restaurant_id AND r.id = c.change_request_id
WHERE c.restaurant_id = @restaurant_id
  AND (NOT @has_cursor::boolean OR c.made_at < @cursor_at OR (c.made_at = @cursor_at AND c.id > @cursor_id))
ORDER BY c.made_at DESC, c.id
LIMIT @page_size;
