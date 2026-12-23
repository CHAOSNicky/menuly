-- Diet and allergen details are confirmed by the restaurant (D-117; doc 05
-- §3.13): who confirmed a version, when and how, and who recorded it when the
-- confirmation was given by phone or WhatsApp. A version that a waiting review
-- request holds can be replaced by a Save, so a target may be set aside as
-- 'replaced'. Expand-only (D-75): four nullable columns and a wider check.

-- +goose Up
ALTER TABLE menu_item_revisions
  ADD COLUMN dietary_confirmed_by uuid REFERENCES users(id),
  ADD COLUMN dietary_confirmed_at timestamptz,
  ADD COLUMN dietary_confirmed_via text CHECK (dietary_confirmed_via IN ('app','phone','whatsapp')),
  ADD COLUMN dietary_recorded_by uuid REFERENCES users(id),
  ADD CONSTRAINT revisions_dietary_confirmation CHECK (
    (dietary_confirmed_by IS NULL) = (dietary_confirmed_at IS NULL)
    AND (dietary_confirmed_by IS NULL) = (dietary_confirmed_via IS NULL)),
  -- Recorded by a team member exactly when not given in the app, and never by
  -- the person who confirmed.
  ADD CONSTRAINT revisions_dietary_recorder CHECK (
    (dietary_recorded_by IS NOT NULL) = (coalesce(dietary_confirmed_via, 'app') <> 'app')
    AND dietary_recorded_by IS DISTINCT FROM coalesce(dietary_confirmed_by, '00000000-0000-0000-0000-000000000000'));

ALTER TABLE review_targets DROP CONSTRAINT review_targets_decision_check;
ALTER TABLE review_targets ADD CONSTRAINT review_targets_decision_check
  CHECK (decision IN ('pending','approved','changes_requested','item_archived','source_changed','replaced'));

-- What was already agreed counts: an approval by the restaurant in the app, or
-- one with evidence by phone or WhatsApp (for the person who agreed, recorded
-- by the employee). Every other approved version stays unconfirmed.
UPDATE menu_item_revisions r
SET dietary_confirmed_by = c.confirmer, dietary_confirmed_at = c.confirmed_at, dietary_confirmed_via = c.via,
    dietary_recorded_by = c.recorder
FROM (
  SELECT DISTINCT ON (a.restaurant_id, a.target_id)
    a.restaurant_id, a.target_id,
    CASE WHEN a.evidence_method IS NULL THEN a.approver_user_id ELSE a.evidence_agreed_by_user_id END AS confirmer,
    coalesce(a.evidence_agreed_at, a.approved_at) AS confirmed_at,
    coalesce(a.evidence_method, 'app') AS via,
    CASE WHEN a.evidence_method IS NOT NULL THEN coalesce(a.recorded_by_user_id, a.approver_user_id) END AS recorder
  FROM approvals a
  WHERE a.target_type = 'item_revision'
    AND ((a.approver_capacity = 'restaurant_approver' AND a.channel IN ('in_app_save_and_approve','in_app_review'))
      OR (a.evidence_method IN ('phone','whatsapp')
          AND a.evidence_agreed_by_user_id <> coalesce(a.recorded_by_user_id, a.approver_user_id)))
  ORDER BY a.restaurant_id, a.target_id, a.approved_at DESC
) c
WHERE r.restaurant_id = c.restaurant_id AND r.id = c.target_id AND r.state = 'approved'
  AND (r.dietary_class IS NOT NULL OR r.jain_friendly OR r.vegan OR r.allergen_state <> 'not_provided');

-- There is no internal review any more: what waited for it waits for the
-- restaurant. Last, because the deferred approved_revision_rule trigger blocks
-- a later ALTER TABLE in the same transaction.
UPDATE menu_item_revisions SET state = 'awaiting_approval', submitted_at = coalesce(submitted_at, now())
WHERE state = 'internal_review';

-- +goose Down
ALTER TABLE review_targets DISABLE TRIGGER review_targets_update_rule;
UPDATE review_targets SET decision = 'item_archived' WHERE decision = 'replaced';
ALTER TABLE review_targets ENABLE TRIGGER review_targets_update_rule;
ALTER TABLE review_targets DROP CONSTRAINT review_targets_decision_check;
ALTER TABLE review_targets ADD CONSTRAINT review_targets_decision_check
  CHECK (decision IN ('pending','approved','changes_requested','item_archived','source_changed'));
ALTER TABLE menu_item_revisions
  DROP CONSTRAINT revisions_dietary_recorder,
  DROP CONSTRAINT revisions_dietary_confirmation,
  DROP COLUMN dietary_recorded_by,
  DROP COLUMN dietary_confirmed_via,
  DROP COLUMN dietary_confirmed_at,
  DROP COLUMN dietary_confirmed_by;
