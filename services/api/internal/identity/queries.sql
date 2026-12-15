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

-- name: RevokeUserSessions :exec
-- Revokes every live session of the user except one (pass the nil UUID to keep none).
UPDATE sessions SET revoked_at = @now
WHERE user_id = @user_id AND revoked_at IS NULL AND id <> @except_id;
