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
SELECT rr.state, rr.pending_count, r.display_name, u.email, u.status,
       EXISTS (
         SELECT 1 FROM restaurant_memberships m
         JOIN role_capabilities rc ON rc.role_id = m.role_id
         WHERE m.restaurant_id = rr.restaurant_id AND m.user_id = u.id
           AND m.status = 'active' AND rc.capability = @capability::text
       )::boolean AS approver
FROM review_requests rr
JOIN restaurants r ON r.id = rr.restaurant_id
JOIN users u ON u.id = @user_id
WHERE rr.restaurant_id = @restaurant_id AND rr.id = @id;

-- name: ChangesRequestedEmailTarget :one
-- The revision of a changes-requested email with its item, the restaurant's
-- name and the user. member is true for a user with an active membership of
-- the restaurant; can_edit for a user holding a role with the capability
-- (restaurants.draft.edit).
SELECT v.state, v.item_id, r.display_name, u.email, u.kind, u.status,
       EXISTS (
         SELECT 1 FROM restaurant_memberships m
         WHERE m.restaurant_id = v.restaurant_id AND m.user_id = u.id AND m.status = 'active'
       )::boolean AS member,
       EXISTS (
         SELECT 1 FROM internal_role_assignments ira
         JOIN role_capabilities rc ON rc.role_id = ira.role_id
         WHERE ira.user_id = u.id AND rc.capability = @capability::text
       )::boolean AS can_edit
FROM menu_item_revisions v
JOIN restaurants r ON r.id = v.restaurant_id
JOIN users u ON u.id = @user_id
WHERE v.restaurant_id = @restaurant_id AND v.id = @id;
