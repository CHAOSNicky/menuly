-- name: AuthEmailToken :one
-- The token of an auth email with its user, locked until the transaction
-- ends so two runs of one job cannot mint at once.
SELECT t.id, t.user_id, t.purpose, t.expires_at, t.used_at, t.sent_at,
       u.email, u.kind, u.status, u.ui_locale
FROM auth_tokens t
JOIN users u ON u.id = t.user_id
WHERE t.id = @id
FOR UPDATE OF t;

-- name: SetTokenHash :execrows
-- Stores the hash of a newly minted token; an earlier hash, and so an
-- earlier link, stops working.
UPDATE auth_tokens SET token_hash = @token_hash
WHERE id = @id AND sent_at IS NULL AND used_at IS NULL;

-- name: MarkTokenSent :execrows
-- Marks the email sent, if the token is still the one this run minted.
UPDATE auth_tokens SET sent_at = @now
WHERE id = @id AND sent_at IS NULL AND token_hash = @token_hash;

-- name: ReviewEmailTarget :one
-- The request of a review email with the restaurant's name, and the user and
-- whether the user is still an active Owner or Manager of the restaurant (an
-- active membership whose role holds the capability, content.approve).
SELECT rr.state, rr.pending_count, rr.locale, r.display_name, u.email, u.status, u.ui_locale,
       EXISTS (
         SELECT 1 FROM restaurant_memberships m
         JOIN member_capabilities rc ON rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
         WHERE m.restaurant_id = rr.restaurant_id AND m.user_id = u.id
           AND m.status = 'active' AND rc.capability = @capability::text
       )::boolean AS approver
FROM review_requests rr
JOIN restaurants r ON r.id = rr.restaurant_id
JOIN users u ON u.id = @user_id
WHERE rr.restaurant_id = @restaurant_id AND rr.id = @id;

-- name: ChangesRequestedEmailTarget :one
-- The revision of a changes-requested email with its item, the restaurant's
-- name and the user. member is true for a restaurant user with an active
-- membership whose role holds restaurant_capability (content.draft.edit);
-- can_edit for an internal user who holds internal_capability
-- (restaurants.draft.edit) and access_capability (restaurants.access_all) and
-- sees the restaurant under the access mode (D-08: every restaurant, or the
-- restaurants assigned to them), as the admin routes require.
SELECT v.state, v.item_id, r.display_name, u.email, u.kind, u.status, u.ui_locale,
       EXISTS (
         SELECT 1 FROM restaurant_memberships m
         JOIN member_capabilities rc ON rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
         WHERE m.restaurant_id = v.restaurant_id AND m.user_id = u.id AND m.status = 'active'
           AND rc.capability = @restaurant_capability::text
       )::boolean AS member,
       (EXISTS (
          SELECT 1 FROM internal_role_assignments ira
          JOIN role_capabilities rc ON rc.role_id = ira.role_id
          WHERE ira.user_id = u.id AND rc.capability = @internal_capability::text)
        AND EXISTS (
          SELECT 1 FROM internal_role_assignments ira
          JOIN role_capabilities rc ON rc.role_id = ira.role_id
          WHERE ira.user_id = u.id AND rc.capability = @access_capability::text)
        AND ((SELECT internal_access_mode FROM platform_settings) = 'all_restaurants'
             OR EXISTS (SELECT 1 FROM internal_restaurant_assignments a
                        WHERE a.user_id = u.id AND a.restaurant_id = v.restaurant_id))
       )::boolean AS can_edit
FROM menu_item_revisions v
JOIN restaurants r ON r.id = v.restaurant_id
JOIN users u ON u.id = @user_id
WHERE v.restaurant_id = @restaurant_id AND v.id = @id;

-- name: TranslationChangesEmailTarget :one
-- The request of a translator's changes email with the restaurant's name and the
-- user. reviewer is true for a user who holds review_capability
-- (translation.review) and access_capability (restaurants.access_all) and sees
-- the restaurant under the access mode (D-08). waiting counts the translations
-- of the decision at decided_at that the user wrote and that are still
-- changes_requested.
SELECT rr.locale, r.display_name, u.email, u.kind, u.status, u.ui_locale,
       (EXISTS (
          SELECT 1 FROM internal_role_assignments ira
          JOIN role_capabilities rc ON rc.role_id = ira.role_id
          WHERE ira.user_id = u.id AND rc.capability = @review_capability::text)
        AND EXISTS (
          SELECT 1 FROM internal_role_assignments ira
          JOIN role_capabilities rc ON rc.role_id = ira.role_id
          WHERE ira.user_id = u.id AND rc.capability = @access_capability::text)
        AND ((SELECT internal_access_mode FROM platform_settings) = 'all_restaurants'
             OR EXISTS (SELECT 1 FROM internal_restaurant_assignments a
                        WHERE a.user_id = u.id AND a.restaurant_id = rr.restaurant_id))
       )::boolean AS reviewer,
       (SELECT count(*) FROM review_targets t
        JOIN translations tr ON tr.restaurant_id = t.restaurant_id AND tr.id = t.target_id
        WHERE t.restaurant_id = rr.restaurant_id AND t.review_request_id = rr.id
          AND t.decision = 'changes_requested' AND t.decided_at = @decided_at
          AND tr.state = 'changes_requested' AND u.id = ANY (tr.editors))::integer AS waiting
FROM review_requests rr
JOIN restaurants r ON r.id = rr.restaurant_id
JOIN users u ON u.id = @user_id
WHERE rr.restaurant_id = @restaurant_id AND rr.id = @id;

-- name: MenuSentBackEmailTarget :one
-- The onboarding approval of a sent back email with the restaurant's name and
-- the user. can_edit as in ChangesRequestedEmailTarget; waiting counts what was
-- sent back at decided_at.
SELECT r.display_name, u.email, u.kind, u.status, u.ui_locale,
       (EXISTS (
          SELECT 1 FROM internal_role_assignments ira
          JOIN role_capabilities rc ON rc.role_id = ira.role_id
          WHERE ira.user_id = u.id AND rc.capability = @edit_capability::text)
        AND EXISTS (
          SELECT 1 FROM internal_role_assignments ira
          JOIN role_capabilities rc ON rc.role_id = ira.role_id
          WHERE ira.user_id = u.id AND rc.capability = @access_capability::text)
        AND ((SELECT internal_access_mode FROM platform_settings) = 'all_restaurants'
             OR EXISTS (SELECT 1 FROM internal_restaurant_assignments a
                        WHERE a.user_id = u.id AND a.restaurant_id = rr.restaurant_id))
       )::boolean AS can_edit,
       (SELECT count(*) FROM review_targets t
        WHERE t.restaurant_id = rr.restaurant_id AND t.review_request_id = rr.id
          AND t.decision = 'changes_requested' AND t.decided_at = @decided_at) AS waiting
FROM review_requests rr
JOIN restaurants r ON r.id = rr.restaurant_id
JOIN users u ON u.id = @user_id
WHERE rr.restaurant_id = @restaurant_id AND rr.id = @id AND rr.kind = 'onboarding';

-- name: OwnerEmailTarget :one
-- The restaurant's name and its active Owner, one at most, whom the emails of
-- the team's changes and of the trial and subscription go to.
SELECT r.display_name, u.id AS user_id, u.email, u.ui_locale
FROM restaurants r
JOIN restaurant_memberships m ON m.restaurant_id = r.id AND m.is_owner AND m.status = 'active'
JOIN users u ON u.id = m.user_id AND u.status = 'active'
WHERE r.id = @restaurant_id;

-- name: UnsentTeamChanges :many
-- The changes nobody was emailed about, oldest first and locked until the email
-- is recorded, so two runs cannot both send them. Names as in ListNotices.
SELECT c.id, c.kind, c.subject_type, c.subject_id,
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
WHERE c.restaurant_id = @restaurant_id AND c.emailed_at IS NULL
ORDER BY c.made_at, c.id
FOR UPDATE OF c;

-- name: MarkTeamChangesEmailed :exec
UPDATE team_changes SET emailed_at = @now WHERE restaurant_id = @restaurant_id AND id = ANY (@ids::uuid[]);

-- name: LockOwnerNotice :one
-- Locked until the email is recorded, so two runs cannot both send it.
-- overtaken: Menuly paused or resumed again since, and only the newest of such
-- notices is sent. IDs are UUIDv7, so a later one is greater.
SELECT n.kind, n.event_on, n.emailed_at, n.skipped_at,
       (n.kind IN ('menuly_paused', 'menuly_resumed') AND EXISTS (
          SELECT 1 FROM owner_notices l
          WHERE l.restaurant_id = n.restaurant_id AND l.kind = n.kind AND l.skipped_at IS NULL AND l.id > n.id
        ))::boolean AS overtaken
FROM owner_notices n
WHERE n.restaurant_id = @restaurant_id AND n.id = @id
FOR UPDATE OF n;

-- name: MarkOwnerNoticeEmailed :exec
UPDATE owner_notices SET emailed_at = @now WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SkipOwnerNotice :exec
UPDATE owner_notices SET skipped_at = @now WHERE restaurant_id = @restaurant_id AND id = @id;
