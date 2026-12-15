-- name: SlugKnown :one
-- Whether a slug belongs to a restaurant now or did before (slugs are never
-- reused, D-02). Run on the app_public pool: both tables are readable there.
SELECT COALESCE(
    EXISTS (SELECT 1 FROM restaurants r WHERE r.slug = @slug::text)
    OR EXISTS (SELECT 1 FROM restaurant_slug_history h WHERE h.slug = @slug::text),
    false)::boolean AS known;

-- name: LockRestaurantMembers :exec
-- Serializes the member changes of one restaurant until the transaction ends.
-- A row lock cannot do it alone: an invitation inserts a row. A waiting change
-- reads the rows as the earlier one left them (each statement takes a new
-- snapshot).
SELECT pg_advisory_xact_lock(hashtextextended('members:' || (@restaurant_id::uuid)::text, 0));

-- name: RestaurantRoleID :one
-- The ID of a restaurant role by its key (data: the key is an argument).
SELECT id FROM roles WHERE key = @key::text AND scope = 'restaurant';

-- name: ListMembers :many
-- The members of a restaurant that are active or invited. An invited member
-- is listed with the name the inviter typed (invited_name): the user row may
-- belong to an account of another restaurant, whose name this one must not
-- see. Once active, the user's own name is shown. A membership invited before
-- invited_name existed shows the email.
SELECT m.id, m.user_id, u.email,
       (CASE WHEN m.status = 'invited' THEN coalesce(m.invited_name, u.email::text) ELSE u.full_name END)::text AS full_name,
       ro.key AS role, m.is_owner, m.status, m.version, m.created_at
FROM restaurant_memberships m
JOIN users u ON u.id = m.user_id
JOIN roles ro ON ro.id = m.role_id
WHERE m.restaurant_id = @restaurant_id AND m.status <> 'removed'
ORDER BY m.is_owner DESC, u.full_name, m.id;

-- name: MemberByID :one
SELECT m.id, m.user_id, m.is_owner, m.status, m.version, ro.key AS role
FROM restaurant_memberships m
JOIN roles ro ON ro.id = m.role_id
WHERE m.id = @id AND m.restaurant_id = @restaurant_id;

-- name: MemberByUser :one
SELECT m.id, m.is_owner, m.status
FROM restaurant_memberships m
WHERE m.restaurant_id = @restaurant_id AND m.user_id = @user_id;

-- name: UserByEmail :one
-- The email column is citext: the match ignores case.
SELECT id, kind, status FROM users WHERE email = @email;

-- name: InsertInvitedUser :exec
-- A user who has not accepted yet: no password, status 'invited'.
INSERT INTO users (id, email, full_name, kind, status, created_at, updated_at)
VALUES (@id, @email::text, @full_name, 'restaurant', 'invited', @now, @now);

-- name: LockInviteEmail :exec
-- Serializes the first invitations of one email across restaurants and the
-- internal-user invitation (key: identity.InviteLockKey), until the
-- transaction ends. The same hash as identity's LockThrottleKey.
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: InsertInvitedMembership :exec
INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status, invited_by, invited_name, created_at, updated_at)
VALUES (@id, @restaurant_id, @user_id, @role_id, false, 'invited', @invited_by, @invited_name, @now, @now);

-- name: ReinviteMembership :execrows
-- Invites a removed or still invited member again, with a role. Never the Owner.
UPDATE restaurant_memberships
SET status = 'invited', role_id = @role_id, invited_by = @invited_by, invited_name = @invited_name, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND NOT is_owner AND status IN ('invited', 'removed');

-- name: ExpireMembershipInvitations :exec
-- Ends the live invitation links of a membership, so only the newest works.
-- expired_at marks them as cut short, so identity.expire_invitations never
-- records them as lapsed.
UPDATE auth_tokens SET expires_at = @now, expired_at = @now
WHERE purpose = 'invitation' AND used_at IS NULL AND expires_at > @now AND @membership_id::uuid = ANY (membership_ids);

-- name: InsertInvitationToken :exec
-- An invitation token without its hash: the notify.auth_email job mints it.
INSERT INTO auth_tokens (id, user_id, purpose, membership_ids, expires_at, created_at)
VALUES (@id, @user_id, 'invitation', @membership_ids::uuid[], @expires_at, @now);

-- name: SetMemberRole :execrows
-- Changes the role of a member who is not the Owner, if the caller saw the
-- current version.
UPDATE restaurant_memberships
SET role_id = @role_id, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND version = @version AND NOT is_owner AND status <> 'removed';

-- name: RemoveMember :execrows
UPDATE restaurant_memberships
SET status = 'removed', version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND NOT is_owner AND status <> 'removed';

-- name: CurrentOwner :one
SELECT id, user_id, version FROM restaurant_memberships
WHERE restaurant_id = @restaurant_id AND is_owner AND status = 'active';

-- name: DemoteOwner :execrows
-- The current Owner becomes the given role (a Manager), if the caller saw
-- the current version.
UPDATE restaurant_memberships
SET is_owner = false, role_id = @role_id, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND is_owner AND status = 'active' AND version = @version;

-- name: PromoteToOwner :execrows
-- Only an active membership of an active restaurant user becomes the Owner's.
UPDATE restaurant_memberships m
SET is_owner = true, role_id = @role_id, version = m.version + 1, updated_at = @now
WHERE m.restaurant_id = @restaurant_id AND m.user_id = @user_id AND m.status = 'active' AND NOT m.is_owner
  AND EXISTS (SELECT 1 FROM users u WHERE u.id = m.user_id AND u.status = 'active' AND u.kind = 'restaurant');
