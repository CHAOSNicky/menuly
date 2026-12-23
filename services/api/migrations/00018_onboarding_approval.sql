-- The onboarding approval replaces the requests of single versions (D-143):
-- requests the team had not sent yet are closed. Sent ones stay open and can
-- still be decided.

-- +goose Up
UPDATE review_requests SET state = 'cancelled', closed_at = now(), version = version + 1
WHERE state = 'draft';

-- +goose Down
-- A cancelled request is not reopened.
SELECT 1;
