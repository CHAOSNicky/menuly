-- The team's changes after onboarding (D-143, D-144; doc 05 §3.13): the
-- onboarding approval as a kind of review request, the end of onboarding, the
-- restaurant's recorded request, the list of changes told to the Owner, and the
-- approval capacity of a save made on such a request. Expand-only (D-75): a
-- column with a default, nullable columns, two new tables and checks that
-- accept every pair the earlier release writes.

-- +goose Up

ALTER TABLE review_requests ADD COLUMN kind text NOT NULL DEFAULT 'items' CHECK (kind IN ('items','onboarding'));
CREATE UNIQUE INDEX one_open_onboarding_request ON review_requests (restaurant_id)
  WHERE kind = 'onboarding' AND state IN ('draft','sent_to_owner');

-- The earlier release can cancel an onboarding approval without stranding its
-- translations.
DROP TRIGGER translations_reopen_on_cancel ON review_requests;
CREATE TRIGGER translations_reopen_on_cancel AFTER UPDATE OF state ON review_requests
  FOR EACH ROW WHEN ((NEW.locale IS NOT NULL OR NEW.kind = 'onboarding') AND NEW.state = 'cancelled' AND OLD.state <> 'cancelled')
  EXECUTE FUNCTION translations_reopen_on_cancel();

-- Set only by the onboarding approval. A restaurant whose status is past
-- 'onboarding' has ended it without them.
ALTER TABLE restaurants
  ADD COLUMN onboarding_approved_at timestamptz,
  ADD COLUMN onboarding_approved_by uuid REFERENCES users(id),
  ADD CONSTRAINT restaurants_onboarding_approval CHECK ((onboarding_approved_at IS NULL) = (onboarding_approved_by IS NULL));
GRANT UPDATE (onboarding_approved_at, onboarding_approved_by) ON restaurants TO app_tenant;

-- Proof that the restaurant asked for a change. Insert only.
CREATE TABLE change_requests (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  asked_by      text NOT NULL CHECK (char_length(asked_by) BETWEEN 1 AND 100),  -- never in a log or an event
  asked_via     text NOT NULL CHECK (asked_via IN ('phone','whatsapp','email','in_person')),
  asked_at      timestamptz NOT NULL,
  note          text CHECK (char_length(note) BETWEEN 1 AND 2000),              -- never in a log or an event
  screenshot_asset_id uuid,          -- private; a foreign key arrives with Photos
  recorded_by   uuid NOT NULL REFERENCES users(id),
  recorded_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  CHECK (note IS NOT NULL OR screenshot_asset_id IS NOT NULL)
);
CREATE INDEX change_requests_recorder_idx ON change_requests (restaurant_id, recorded_by, recorded_at DESC);

-- What the team changed, for the Owner's notices. Only the mark that a change
-- was emailed is ever set later.
CREATE TABLE team_changes (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL REFERENCES restaurants(id),
  change_request_id uuid,            -- null for a change that needs no request
  event_id          uuid NOT NULL,   -- the audit event of the change
  kind              text NOT NULL CHECK (kind IN
                    ('text','price','availability','structure','visibility','settings','translation','languages','dietary')),
  subject_type      text NOT NULL CHECK (char_length(subject_type) BETWEEN 1 AND 40),
  subject_id        uuid NOT NULL,
  detail            jsonb NOT NULL DEFAULT '{}',
  made_by           uuid NOT NULL REFERENCES users(id),
  made_at           timestamptz NOT NULL,
  emailed_at        timestamptz,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, change_request_id) REFERENCES change_requests (restaurant_id, id)
);
CREATE INDEX team_changes_list_idx ON team_changes (restaurant_id, made_at DESC, id);
CREATE INDEX team_changes_unsent_idx ON team_changes (restaurant_id, made_at) WHERE emailed_at IS NULL;

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['change_requests', 'team_changes'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant_isolation ON %I TO app_tenant
      USING (restaurant_id = app_current_restaurant())
      WITH CHECK (restaurant_id = app_current_restaurant())', t);
    EXECUTE format('CREATE POLICY migrator_all ON %I TO app_migrator USING (true) WITH CHECK (true)', t);
    EXECUTE format('CREATE POLICY readonly_read ON %I FOR SELECT TO app_readonly USING (true)', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT, INSERT ON change_requests, team_changes TO app_tenant;
GRANT SELECT ON change_requests, team_changes TO app_platform, app_readonly;
GRANT UPDATE (emailed_at) ON team_changes TO app_platform;

-- A save by the team on the restaurant's request (D-144).
ALTER TABLE approvals ADD COLUMN change_request_id uuid;
ALTER TABLE approvals ADD FOREIGN KEY (restaurant_id, change_request_id) REFERENCES change_requests (restaurant_id, id);
ALTER TABLE approvals DROP CONSTRAINT approvals_approver_capacity_check;
ALTER TABLE approvals ADD CONSTRAINT approvals_approver_capacity_check CHECK (approver_capacity IN
  ('restaurant_approver','menuly_language_approver','menuly_on_behalf','platform_owner_own_edit','menuly_on_request'));
ALTER TABLE approvals DROP CONSTRAINT approvals_capacity_channel;
ALTER TABLE approvals ADD CONSTRAINT approvals_capacity_channel CHECK (
  (approver_capacity = 'restaurant_approver' AND channel IN ('in_app_save_and_approve','in_app_review','external_recorded'))
  OR (approver_capacity = 'menuly_on_behalf' AND channel = 'internal_on_behalf')
  OR (approver_capacity = 'platform_owner_own_edit' AND channel = 'in_app_save_and_approve')
  OR (approver_capacity = 'menuly_language_approver' AND channel = 'in_app_review')
  OR (approver_capacity = 'menuly_on_request' AND channel = 'in_app_save_and_approve'));
ALTER TABLE approvals ADD CONSTRAINT approvals_change_request CHECK
  ((change_request_id IS NOT NULL) = (approver_capacity = 'menuly_on_request'));

-- +goose Down
ALTER TABLE approvals DROP CONSTRAINT approvals_change_request;
ALTER TABLE approvals DROP CONSTRAINT approvals_capacity_channel;
ALTER TABLE approvals ADD CONSTRAINT approvals_capacity_channel CHECK (
  (approver_capacity = 'restaurant_approver' AND channel IN ('in_app_save_and_approve','in_app_review','external_recorded'))
  OR (approver_capacity = 'menuly_on_behalf' AND channel = 'internal_on_behalf')
  OR (approver_capacity = 'platform_owner_own_edit' AND channel = 'in_app_save_and_approve')
  OR (approver_capacity = 'menuly_language_approver' AND channel = 'in_app_review'));
ALTER TABLE approvals DROP CONSTRAINT approvals_approver_capacity_check;
ALTER TABLE approvals ADD CONSTRAINT approvals_approver_capacity_check CHECK (approver_capacity IN
  ('restaurant_approver','menuly_language_approver','menuly_on_behalf','platform_owner_own_edit'));
ALTER TABLE approvals DROP COLUMN change_request_id;
DROP TABLE team_changes;
DROP TABLE change_requests;
ALTER TABLE restaurants
  DROP CONSTRAINT restaurants_onboarding_approval,
  DROP COLUMN onboarding_approved_at,
  DROP COLUMN onboarding_approved_by;
DROP TRIGGER translations_reopen_on_cancel ON review_requests;
CREATE TRIGGER translations_reopen_on_cancel AFTER UPDATE OF state ON review_requests
  FOR EACH ROW WHEN (NEW.locale IS NOT NULL AND NEW.state = 'cancelled' AND OLD.state <> 'cancelled')
  EXECUTE FUNCTION translations_reopen_on_cancel();
DROP INDEX one_open_onboarding_request;
ALTER TABLE review_requests DROP COLUMN kind;
