-- The daily job identity.expire_invitations marks an invitation token it has
-- recorded as expired (T5). The column is added empty and nullable: the T4
-- release never reads or writes it, so the switch back to that release keeps
-- working (D-75).

-- +goose Up
ALTER TABLE auth_tokens ADD COLUMN expired_at timestamptz;
CREATE INDEX auth_tokens_unrecorded_expiry ON auth_tokens (expires_at)
  WHERE purpose = 'invitation' AND used_at IS NULL AND expired_at IS NULL;

-- +goose Down
DROP INDEX auth_tokens_unrecorded_expiry;
ALTER TABLE auth_tokens DROP COLUMN expired_at;
