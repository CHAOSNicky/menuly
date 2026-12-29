-- name: InsertSession :exec
INSERT INTO sessions (id, user_id, token_hash, app, mfa_verified_at, created_at, last_seen_at,
                      idle_expires_at, absolute_expires_at, device_class)
VALUES (@id, @user_id, @token_hash, @app, @mfa_verified_at, @now, @now,
        @idle_expires_at, @absolute_expires_at, @device_class);

-- name: SessionByTokenHash :one
-- A session that is unknown, revoked or past its idle or absolute expiry is not found.
SELECT id, user_id, app, mfa_verified_at, device_class, last_seen_at,
       idle_expires_at, absolute_expires_at
FROM sessions
WHERE token_hash = @token_hash
  AND app = @app
  AND revoked_at IS NULL
  AND idle_expires_at > @now
  AND absolute_expires_at > @now;

-- name: TouchSession :exec
-- Moves the idle expiry; at most once per minute (last_seen_at guard). The
-- absolute expiry is never changed.
UPDATE sessions
SET last_seen_at = @now, idle_expires_at = @idle_expires_at
WHERE id = @id
  AND revoked_at IS NULL
  AND last_seen_at <= @touched_before;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = @now WHERE id = @id AND revoked_at IS NULL;

-- name: RevokeLiveSession :execrows
-- Revokes a session that is still live; the row count says whether this call did it.
UPDATE sessions SET revoked_at = @now
WHERE id = @id AND revoked_at IS NULL
  AND idle_expires_at > @now AND absolute_expires_at > @now;

-- name: RevokeUserSessions :execrows
-- Revokes every live session of the user except one (pass the nil UUID to keep none).
UPDATE sessions SET revoked_at = @now
WHERE user_id = @user_id AND revoked_at IS NULL AND id <> @except_id;

-- name: EndClosedRestaurantSessions :one
-- Members of a closed restaurant without another open one (D-04); the function
-- reads the memberships of other restaurants, which the API cannot.
SELECT end_closed_restaurant_sessions(@restaurant_id::uuid, @now::timestamptz)::bigint;

-- name: UserByEmail :one
-- The email column is citext: the match ignores case.
SELECT id, email, password_hash, full_name, kind, status, ui_locale
FROM users WHERE email = @email;

-- name: UserByID :one
SELECT id, email, full_name, kind, status, ui_locale,
       EXISTS (SELECT 1 FROM totp_factors f WHERE f.user_id = users.id AND f.enrolled_at IS NOT NULL) AS factor_enrolled
FROM users WHERE id = @id;

-- name: PasswordHashByID :one
SELECT password_hash FROM users WHERE id = @id;

-- name: FactorEnrolled :one
SELECT EXISTS (SELECT 1 FROM totp_factors WHERE user_id = @user_id AND enrolled_at IS NOT NULL);

-- name: SetUILocale :exec
UPDATE users SET ui_locale = @ui_locale, updated_at = @now WHERE id = @id;

-- name: SetLastLogin :exec
UPDATE users SET last_login_at = @now WHERE id = @id;

-- name: SetPasswordHash :exec
UPDATE users SET password_hash = @password_hash, updated_at = @now WHERE id = @id;

-- name: ActiveMemberships :many
-- The user's active memberships, read through restaurant_memberships.self_read
-- and restaurants.member_read (app.user_id set), with the capabilities of the
-- role that the restaurant's switches leave on.
SELECT m.restaurant_id, r.display_name, r.dashboard_access, ro.key AS role,
       coalesce(array_agg(rc.capability ORDER BY rc.capability) FILTER (WHERE rc.capability IS NOT NULL), '{}')::text[] AS capabilities
FROM restaurant_memberships m
JOIN restaurants r ON r.id = m.restaurant_id
JOIN roles ro ON ro.id = m.role_id
LEFT JOIN member_capabilities rc ON rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
WHERE m.user_id = @user_id AND m.status = 'active'
GROUP BY m.restaurant_id, r.display_name, r.dashboard_access, ro.key
ORDER BY r.display_name, m.restaurant_id;

-- name: InternalRoles :many
SELECT ro.key,
       coalesce(array_agg(rc.capability ORDER BY rc.capability) FILTER (WHERE rc.capability IS NOT NULL), '{}')::text[] AS capabilities
FROM internal_role_assignments a
JOIN roles ro ON ro.id = a.role_id AND ro.scope = 'internal'
LEFT JOIN role_capabilities rc ON rc.role_id = ro.id
WHERE a.user_id = @user_id
GROUP BY ro.key
ORDER BY ro.key;

-- name: LockThrottleKey :exec
-- Serializes the attempts of one throttle key until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: ThrottleLocked :one
-- A lock row (key 'lock:<key>') starts the 15-minute refusal of a key.
SELECT EXISTS (SELECT 1 FROM auth_failures WHERE key = @lock_key AND window_start > @since);

-- name: CountFailures :one
-- The failures of a throttle key since a time.
SELECT coalesce(sum(count), 0)::int FROM auth_failures WHERE key = @key AND window_start > @since;

-- name: AddFailure :exec
-- One row per instant a failure was counted; failures at the same instant add up.
INSERT INTO auth_failures (key, window_start, count) VALUES (@key, @now, 1)
ON CONFLICT (key, window_start) DO UPDATE SET count = auth_failures.count + 1;

-- name: AddLock :exec
INSERT INTO auth_failures (key, window_start, count) VALUES (@lock_key, @now, 1)
ON CONFLICT (key, window_start) DO NOTHING;

-- name: RemoveFailure :exec
-- Takes back one failure counted at an instant.
UPDATE auth_failures SET count = count - 1 WHERE key = @key AND window_start = @at;

-- name: DeleteEmptyFailures :exec
DELETE FROM auth_failures WHERE key = @key AND count <= 0;

-- name: RemoveLock :exec
DELETE FROM auth_failures WHERE key = @lock_key AND window_start = @at;

-- name: ClearFailures :exec
-- The failures and the lock of a key.
DELETE FROM auth_failures WHERE key = @key OR key = 'lock:' || @key::text;

-- name: StartEnrolment :execrows
-- Stores a pending factor, replacing a pending one; an enrolled factor is
-- kept, and the row count is then 0.
INSERT INTO totp_factors (user_id, secret_encrypted) VALUES (@user_id, @secret_encrypted)
ON CONFLICT (user_id) DO UPDATE SET secret_encrypted = EXCLUDED.secret_encrypted, last_used_step = NULL
WHERE totp_factors.enrolled_at IS NULL;

-- name: TOTPFactor :one
SELECT secret_encrypted, (enrolled_at IS NOT NULL)::boolean AS enrolled, last_used_step
FROM totp_factors WHERE user_id = @user_id;

-- name: ConfirmEnrolment :execrows
-- Enrols the pending factor whose secret the code was checked against, and
-- claims the code's step.
UPDATE totp_factors SET enrolled_at = @now, last_used_step = @step::bigint
WHERE user_id = @user_id AND enrolled_at IS NULL AND secret_encrypted = @secret_encrypted;

-- name: ClaimTOTPStep :execrows
-- A code works once: of two uses of one step, only one updates the row.
UPDATE totp_factors SET last_used_step = @step::bigint
WHERE user_id = @user_id AND enrolled_at IS NOT NULL
  AND (last_used_step IS NULL OR last_used_step < @step::bigint);

-- name: DeleteRecoveryCodes :exec
DELETE FROM recovery_codes WHERE user_id = @user_id;

-- name: InsertRecoveryCode :exec
INSERT INTO recovery_codes (id, user_id, code_hash, created_at) VALUES (@id, @user_id, @code_hash, @now);

-- name: UnusedRecoveryCodes :many
SELECT id, code_hash FROM recovery_codes WHERE user_id = @user_id AND used_at IS NULL ORDER BY created_at, id;

-- name: UseRecoveryCode :execrows
-- A recovery code works once: of two uses, only one updates the row.
UPDATE recovery_codes SET used_at = @now WHERE id = @id AND used_at IS NULL;

-- name: CountUnusedRecoveryCodes :one
SELECT count(*)::int FROM recovery_codes WHERE user_id = @user_id AND used_at IS NULL;

-- name: InsertAuthToken :exec
-- An email token without its hash: the notify.auth_email job mints it.
INSERT INTO auth_tokens (id, user_id, purpose, membership_ids, expires_at, created_at)
VALUES (@id, @user_id, @purpose, @membership_ids::uuid[], @expires_at, @now);

-- name: CountResetTokensSince :one
-- The password reset emails of a user since a time (D-102): every reset token
-- row counts, used or not.
SELECT count(*)::int FROM auth_tokens
WHERE user_id = @user_id AND purpose = 'password_reset' AND created_at > @since;

-- name: ExpireLiveTokens :exec
-- Ends the user's live tokens of a purpose, so only the newest link works.
-- An invitation cut short gets expired_at too, so identity.expire_invitations
-- never records it as lapsed.
UPDATE auth_tokens SET expires_at = @now,
  expired_at = CASE WHEN purpose = 'invitation' THEN @now::timestamptz END
WHERE user_id = @user_id AND purpose = @purpose AND used_at IS NULL AND expires_at > @now;

-- name: ResetTokenUser :one
-- The user of a live password reset token.
SELECT t.user_id, u.kind, u.status
FROM auth_tokens t
JOIN users u ON u.id = t.user_id
WHERE t.token_hash = @token_hash AND t.purpose = 'password_reset'
  AND t.used_at IS NULL AND t.expires_at > @now;

-- name: UseResetToken :execrows
-- A reset token works once: of two uses, only one updates the row.
UPDATE auth_tokens SET used_at = @now
WHERE token_hash = @token_hash AND user_id = @user_id AND purpose = 'password_reset'
  AND used_at IS NULL AND expires_at > @now;

-- name: UseResetTokens :exec
-- Ends every other live reset token of the user.
UPDATE auth_tokens SET used_at = @now
WHERE user_id = @user_id AND purpose = 'password_reset' AND used_at IS NULL;

-- name: InvitationToken :one
-- The live invitation token with its user.
SELECT t.id, t.user_id, t.membership_ids, t.created_at, u.kind, u.status
FROM auth_tokens t
JOIN users u ON u.id = t.user_id
WHERE t.token_hash = @token_hash AND t.purpose = 'invitation'
  AND t.used_at IS NULL AND t.expires_at > @now;

-- name: UseInvitationToken :execrows
-- An invitation token works once: of two uses, only one updates the row.
UPDATE auth_tokens SET used_at = @now
WHERE id = @id AND purpose = 'invitation' AND used_at IS NULL AND expires_at > @now;

-- name: InvitedMemberships :many
-- The still invited memberships of a token, read through
-- restaurant_memberships.self_read (app.user_id set).
SELECT m.id, m.restaurant_id, m.is_owner, ro.key AS role
FROM restaurant_memberships m
JOIN roles ro ON ro.id = m.role_id
WHERE m.id = ANY (@ids::uuid[]) AND m.user_id = @user_id AND m.status = 'invited'
ORDER BY m.restaurant_id, m.id;

-- name: RestaurantHasActiveOwner :one
-- Needs app.restaurant_id set to the restaurant. The accept of an Owner
-- invitation asks this under the restaurant's member lock, so the unique
-- index one_owner_per_restaurant is never what refuses a second Owner.
SELECT EXISTS (SELECT 1 FROM restaurant_memberships WHERE restaurant_id = @restaurant_id AND is_owner AND status = 'active')::boolean AS has_owner;

-- name: ActivateMembership :execrows
-- Needs app.restaurant_id set to the membership's restaurant.
UPDATE restaurant_memberships
SET status = 'active', version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND user_id = @user_id AND status = 'invited';

-- name: LockRestaurantMembers :exec
-- Serializes the member changes of one restaurant until the transaction ends.
-- The same lock as the member service's (internal/tenancy): an accept, a
-- removal and a re-invitation of one membership must not interleave.
SELECT pg_advisory_xact_lock(hashtextextended('members:' || (@restaurant_id::uuid)::text, 0));

-- name: ActivateInvitedUser :execrows
-- The invitation link proves the email: the user becomes active with the
-- password they chose, and the name they gave if any. No row means another
-- accept activated the user first.
UPDATE users
SET password_hash = @password_hash, full_name = coalesce(sqlc.narg('full_name')::text, full_name),
    status = 'active', email_verified_at = @now, updated_at = @now
WHERE id = @id AND status = 'invited';

-- name: LockInternalOwners :exec
-- Serializes every change that can lower the number of users who hold the
-- internal-users capability (D-50), until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended('internal_users.platform_owners', 0));

-- name: ListInternalUsers :many
SELECT u.id, u.email, u.full_name, u.status, u.last_login_at, u.created_at,
       EXISTS (SELECT 1 FROM totp_factors f WHERE f.user_id = u.id AND f.enrolled_at IS NOT NULL) AS totp_enrolled,
       coalesce(array_agg(ro.key ORDER BY ro.key) FILTER (WHERE ro.key IS NOT NULL), '{}')::text[] AS roles
FROM users u
LEFT JOIN internal_role_assignments a ON a.user_id = u.id
LEFT JOIN roles ro ON ro.id = a.role_id AND ro.scope = 'internal'
WHERE u.kind = 'internal'
GROUP BY u.id
ORDER BY u.created_at, u.id;

-- name: InternalRolesByKey :many
-- The internal roles among the keys.
SELECT id, key FROM roles WHERE scope = 'internal' AND key = ANY (@keys::text[]) ORDER BY key;

-- name: InternalUserRoleKeys :many
SELECT ro.key
FROM internal_role_assignments a
JOIN roles ro ON ro.id = a.role_id AND ro.scope = 'internal'
WHERE a.user_id = @user_id
ORDER BY ro.key;

-- name: InternalUserForUpdate :one
-- The internal user, locked until the transaction ends.
SELECT id, email, status FROM users WHERE id = @id AND kind = 'internal' FOR UPDATE;

-- name: UserForUpdate :one
SELECT id, kind, status FROM users WHERE id = @id FOR UPDATE;

-- name: InsertInvitedInternalUser :exec
INSERT INTO users (id, email, full_name, kind, status, ui_locale, created_at, updated_at)
VALUES (@id, @email, @full_name, 'internal', 'invited', coalesce(sqlc.narg('ui_locale')::text, 'en'), @now, @now);

-- name: ReinviteInternalUser :exec
UPDATE users SET full_name = @full_name, ui_locale = coalesce(sqlc.narg('ui_locale')::text, ui_locale), updated_at = @now
WHERE id = @id AND kind = 'internal' AND status = 'invited';

-- name: DeleteInternalRoleAssignments :exec
DELETE FROM internal_role_assignments WHERE user_id = @user_id;

-- name: InsertInternalRoleAssignment :exec
INSERT INTO internal_role_assignments (user_id, role_id, granted_by, granted_at)
VALUES (@user_id, @role_id, sqlc.narg('granted_by'), @now);

-- name: RolesHoldCapability :one
SELECT EXISTS (SELECT 1 FROM role_capabilities WHERE role_id = ANY (@role_ids::uuid[]) AND capability = @capability::text);

-- name: UserHoldsCapability :one
SELECT EXISTS (
  SELECT 1 FROM internal_role_assignments a
  JOIN role_capabilities rc ON rc.role_id = a.role_id
  WHERE a.user_id = @user_id AND rc.capability = @capability::text);

-- name: CountActiveCapabilityHolders :one
-- The active internal users who hold the capability through a role.
SELECT count(DISTINCT u.id)::int
FROM users u
JOIN internal_role_assignments a ON a.user_id = u.id
JOIN role_capabilities rc ON rc.role_id = a.role_id
WHERE u.kind = 'internal' AND u.status = 'active' AND rc.capability = @capability::text;

-- name: DisableUser :exec
UPDATE users SET status = 'disabled', updated_at = @now WHERE id = @id;

-- name: DeleteTOTPFactor :exec
DELETE FROM totp_factors WHERE user_id = @user_id;

