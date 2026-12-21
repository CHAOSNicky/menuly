-- Review request targets can be removed while the request is a draft (T8):
-- the team edits the list of items before it sends the request. Expand-only
-- (D-75): a grant and a trigger, nothing the earlier release reads or writes.
--
-- Once a request is sent a target is evidence of what the restaurant was asked
-- and decided, so a delete of any target of a request that is not a draft is
-- refused by the database, whoever issues it.

-- +goose Up

GRANT DELETE ON review_targets TO app_tenant, app_platform;

-- +goose StatementBegin
CREATE FUNCTION review_targets_delete_rule() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF (SELECT state FROM review_requests WHERE restaurant_id = OLD.restaurant_id AND id = OLD.review_request_id) IS DISTINCT FROM 'draft' THEN
    RAISE EXCEPTION 'review target % belongs to a request that is not a draft', OLD.id USING ERRCODE = '23514';
  END IF;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER review_targets_delete_rule BEFORE DELETE ON review_targets
  FOR EACH ROW EXECUTE FUNCTION review_targets_delete_rule();

-- +goose Down
DROP TRIGGER review_targets_delete_rule ON review_targets;
DROP FUNCTION review_targets_delete_rule();
REVOKE DELETE ON review_targets FROM app_tenant, app_platform;
