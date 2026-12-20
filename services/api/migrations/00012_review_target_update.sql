-- Review targets are evidence of what the restaurant was asked and decided
-- (T8 review). Expand-only (D-75): a trigger, nothing the earlier release
-- reads or writes in a way it refuses.
--
-- The identity of a target (request, type, target) never changes. While the
-- request is a draft only the hash changes: the team edits the list and the
-- send freezes each target's hash. Once the request is not a draft the hash
-- never changes, a pending target of a sent request is decided once, and a
-- decided target never changes again. The database refuses the rest, whoever
-- issues it.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION review_targets_update_rule() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  request_state text;
BEGIN
  SELECT state INTO request_state FROM review_requests WHERE restaurant_id = OLD.restaurant_id AND id = OLD.review_request_id;
  IF NEW.id <> OLD.id OR NEW.restaurant_id <> OLD.restaurant_id OR NEW.review_request_id <> OLD.review_request_id
     OR NEW.target_type <> OLD.target_type OR NEW.target_id <> OLD.target_id THEN
    RAISE EXCEPTION 'review target % cannot move to another request or target', OLD.id USING ERRCODE = '23514';
  END IF;
  IF OLD.decision <> 'pending' THEN
    RAISE EXCEPTION 'review target % was decided and cannot change', OLD.id USING ERRCODE = '23514';
  END IF;
  IF request_state IS NOT DISTINCT FROM 'draft' THEN
    IF NEW.decision <> 'pending' OR NEW.approval_id IS NOT NULL OR NEW.comment IS NOT NULL
       OR NEW.decided_at IS NOT NULL OR NEW.decided_by IS NOT NULL THEN
      RAISE EXCEPTION 'review target % of a draft request cannot be decided', OLD.id USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
  END IF;
  IF NEW.target_content_sha256 <> OLD.target_content_sha256 THEN
    RAISE EXCEPTION 'review target % of a sent request keeps its hash', OLD.id USING ERRCODE = '23514';
  END IF;
  IF request_state IS DISTINCT FROM 'sent_to_owner' AND ROW(NEW.*) IS DISTINCT FROM ROW(OLD.*) THEN
    RAISE EXCEPTION 'review target % of a closed request cannot change', OLD.id USING ERRCODE = '23514';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER review_targets_update_rule BEFORE UPDATE ON review_targets
  FOR EACH ROW EXECUTE FUNCTION review_targets_update_rule();

-- +goose Down
DROP TRIGGER review_targets_update_rule ON review_targets;
DROP FUNCTION review_targets_update_rule();
