-- name: ListTemplates :many
SELECT key, name FROM menu_templates WHERE status = 'active' ORDER BY sort_order, key;

-- name: DisplayName :one
SELECT display_name FROM restaurants WHERE id = @id;

-- name: ShownRevision :one
-- The open version if there is one, else the approved one.
SELECT id, revision_no, state, review_comment, template_key, display_name, slogan_en, description_en, main_colour,
       accent_colour, effects, logo_asset_id, cover_asset_id, coalesce(google_rating::text, '')::text AS google_rating,
       google_reviews, content_sha256
FROM branding_revisions
WHERE restaurant_id = @restaurant_id AND state IN ('waiting', 'changes_requested', 'approved')
ORDER BY state = 'approved'
LIMIT 1;

-- name: ApprovedRevision :one
SELECT id, revision_no, state, review_comment, template_key, display_name, slogan_en, description_en, main_colour,
       accent_colour, effects, logo_asset_id, cover_asset_id, coalesce(google_rating::text, '')::text AS google_rating,
       google_reviews, content_sha256
FROM branding_revisions
WHERE restaurant_id = @restaurant_id AND state = 'approved';

-- name: RevisionByID :one
SELECT id, revision_no, state, review_comment, template_key, display_name, slogan_en, description_en, main_colour,
       accent_colour, effects, logo_asset_id, cover_asset_id, coalesce(google_rating::text, '')::text AS google_rating,
       google_reviews, content_sha256
FROM branding_revisions
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ApproveWaitingRevision :execrows
UPDATE branding_revisions
SET state = 'approved', confirmed_by = @confirmed_by, confirmed_at = @confirmed_at, confirmed_via = 'onboarding_approval'
WHERE restaurant_id = @restaurant_id AND id = @id AND state = 'waiting';

-- name: SendBackRevision :one
UPDATE branding_revisions SET state = 'changes_requested', review_comment = @comment::text
WHERE restaurant_id = @restaurant_id AND id = @id AND state = 'waiting'
RETURNING created_by;

-- name: LastRevisionNo :one
SELECT coalesce(max(revision_no), 0)::int FROM branding_revisions WHERE restaurant_id = @restaurant_id;

-- name: SupersedeRevisions :many
-- Ends the versions in the states, and answers the state each had.
WITH old AS (
  SELECT b.id, b.state FROM branding_revisions b
  WHERE b.restaurant_id = @restaurant_id AND b.state = ANY(@states::text[])
  FOR UPDATE
)
UPDATE branding_revisions r SET state = 'superseded'
FROM old WHERE r.restaurant_id = @restaurant_id AND r.id = old.id
RETURNING r.id, old.state;

-- name: InsertRevision :exec
INSERT INTO branding_revisions (id, restaurant_id, revision_no, template_key, display_name, slogan_en, description_en,
  main_colour, accent_colour, effects, logo_asset_id, cover_asset_id, google_rating, google_reviews, content_sha256, state,
  confirmed_by, confirmed_at, confirmed_via, created_by, created_at)
VALUES (@id, @restaurant_id, @revision_no, @template_key, @display_name, @slogan_en, @description_en,
  @main_colour, @accent_colour, @effects, @logo_asset_id, @cover_asset_id,
  nullif(@google_rating::text, '')::numeric, @google_reviews, @content_sha256, @state,
  @confirmed_by, @confirmed_at, @confirmed_via, @created_by, @created_at);

-- name: SetApprovedRevision :exec
UPDATE restaurants SET approved_branding_revision_id = @revision_id::uuid, display_name = @display_name,
  updated_at = @now
WHERE id = @id;

-- name: InsertApproval :exec
INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity,
  approved_at, channel, recorded_at, change_request_id, review_target_id)
VALUES (@id, @restaurant_id, 'branding_revision', @target_id, @target_content_sha256, @approver_user_id, @approver_capacity,
  @now, @channel, @now, @change_request_id, @review_target_id);

-- name: PictureAsset :one
-- A checked logo or cover of the restaurant.
SELECT id FROM media_assets
WHERE restaurant_id = @restaurant_id AND id = @id AND purpose IN ('logo', 'cover')
  AND validation_state = 'valid' AND deleted_at IS NULL;
