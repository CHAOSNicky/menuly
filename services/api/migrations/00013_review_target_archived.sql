-- An archived item leaves the review requests that were sent with it (T8
-- review, the founder's decision of 2026-12-20). Archiving an item sets its
-- pending targets of sent requests aside with the decision item_archived; the
-- request counts them in archived_count and closes once nothing is pending.
-- Expand-only (D-75): a nullable-free column with a default, and a wider check
-- that the earlier release never writes against.

-- +goose Up
ALTER TABLE review_requests
  ADD COLUMN archived_count int NOT NULL DEFAULT 0 CHECK (archived_count >= 0);

ALTER TABLE review_targets DROP CONSTRAINT review_targets_decision_check;
ALTER TABLE review_targets ADD CONSTRAINT review_targets_decision_check
  CHECK (decision IN ('pending','approved','changes_requested','item_archived'));

-- +goose Down
-- A set-aside target is pending again; the update rule of 00012 would refuse
-- that, so it is switched off for the statement.
ALTER TABLE review_targets DISABLE TRIGGER review_targets_update_rule;
UPDATE review_targets SET decision = 'pending', decided_at = NULL WHERE decision = 'item_archived';
ALTER TABLE review_targets ENABLE TRIGGER review_targets_update_rule;
UPDATE review_requests SET pending_count = pending_count + archived_count,
  state = CASE WHEN archived_count > 0 AND state IN ('completed','partially_completed') THEN 'sent_to_owner' ELSE state END,
  closed_at = CASE WHEN archived_count > 0 AND state IN ('completed','partially_completed') THEN NULL ELSE closed_at END
  WHERE archived_count > 0;
ALTER TABLE review_targets DROP CONSTRAINT review_targets_decision_check;
ALTER TABLE review_targets ADD CONSTRAINT review_targets_decision_check
  CHECK (decision IN ('pending','approved','changes_requested'));
ALTER TABLE review_requests DROP COLUMN archived_count;
