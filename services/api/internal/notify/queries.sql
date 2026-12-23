-- name: AuthEmailToken :one
-- The token of an auth email with its user, locked until the transaction
-- ends so two runs of one job cannot mint at once.
SELECT t.id, t.user_id, t.purpose, t.expires_at, t.used_at, t.sent_at,
       u.email, u.kind, u.status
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
SELECT v.state, v.item_id, r.display_name, u.email, u.kind, u.status,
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
SELECT rr.locale, r.display_name, u.email, u.kind, u.status,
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
