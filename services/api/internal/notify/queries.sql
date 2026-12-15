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
