-- Content workflow (T8): the offers of an item revision, review requests and
-- their targets, approvals, and the database rules around the approved
-- revision of an item (doc 05 §3.3, §3.5; D-10 to D-12, D-20, D-108 to D-110).
-- Expand-only (D-75): every change adds a table, an index, a trigger or a
-- nullable column, and the T7 release neither reads nor writes any of it.
--
-- Only review_requests has an internal_read policy (doc 05 §2): the team's
-- queue lists requests of every restaurant. The other tables are read through
-- a restaurant transaction opened for the restaurant in the path.

-- +goose Up

-- The comment of a changes-requested decision. It is not content (the
-- immutability trigger of the revision ignores it).
ALTER TABLE menu_item_revisions
  ADD COLUMN review_comment text CHECK (char_length(review_comment) <= 1000);

-- Offers (D-20 [C]): the offer price per price entry, keyed by the entry's ID.
-- The validity dates are columns of the revision (T7).
CREATE TABLE menu_item_revision_offers (
  restaurant_id      uuid NOT NULL,
  revision_id        uuid NOT NULL,
  price_entry_id     uuid NOT NULL,              -- menu_item_price_entries.id; no FK: the entry may be removed later
  offer_amount_paise bigint NOT NULL CHECK (offer_amount_paise > 0),
  PRIMARY KEY (revision_id, price_entry_id),
  FOREIGN KEY (restaurant_id, revision_id) REFERENCES menu_item_revisions (restaurant_id, id) ON DELETE CASCADE
);

-- Offer rows follow the rule of the revision's content: they change only
-- while the revision is a draft. The parent is read as the caller (RLS) with
-- FOR SHARE, so an offer change that starts while another transaction submits
-- the revision waits for it, then reads the committed state and is refused.
-- A parent that is gone (a cascade delete) is not an offer change.
-- +goose StatementBegin
CREATE FUNCTION revision_offer_immutable() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  rev uuid;
  parent_state text;
BEGIN
  FOREACH rev IN ARRAY CASE TG_OP
      WHEN 'INSERT' THEN ARRAY[NEW.revision_id]
      WHEN 'DELETE' THEN ARRAY[OLD.revision_id]
      ELSE ARRAY[OLD.revision_id, NEW.revision_id] END
  LOOP
    SELECT state INTO parent_state FROM menu_item_revisions WHERE id = rev FOR SHARE;
    IF FOUND AND parent_state <> 'draft' THEN
      RAISE EXCEPTION 'revision_content_immutable' USING ERRCODE = 'check_violation';
    END IF;
  END LOOP;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER revision_offer_immutable
  BEFORE INSERT OR UPDATE OR DELETE ON menu_item_revision_offers
  FOR EACH ROW EXECUTE FUNCTION revision_offer_immutable();

-- One approved revision per item (doc 04 invariant 2). A new approval
-- supersedes the old one in the same transaction, before it approves.
CREATE UNIQUE INDEX one_approved_revision_per_item ON menu_item_revisions (item_id) WHERE state = 'approved';

-- Invariant 2 at commit: every approved_revision_id names an approved revision
-- of the same item and restaurant. The trigger runs on the item (a pointer is
-- set) and on a revision (its state changes), re-reads the item's pointer as it
-- is at commit and checks it, so the order of the statements in a transaction
-- does not matter. Both rows are read with FOR SHARE: a concurrent transaction
-- that changes the item's pointer or the pointed revision's state and commits
-- first is seen, and one that has not committed makes this commit wait (or one
-- of the two fail on a deadlock), so two transactions cannot both commit a
-- pointer at a revision the other one left. It runs as the caller: the rows
-- belong to the caller's restaurant.
-- +goose StatementBegin
CREATE FUNCTION approved_revision_rule() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  target uuid;
  pointer uuid;
  rid uuid;
BEGIN
  IF TG_TABLE_NAME = 'menu_items' THEN
    target := NEW.id;
  ELSE
    target := NEW.item_id;
  END IF;
  SELECT approved_revision_id, restaurant_id INTO pointer, rid FROM menu_items WHERE id = target FOR SHARE;
  IF NOT FOUND OR pointer IS NULL THEN
    RETURN NULL;
  END IF;
  PERFORM 1 FROM menu_item_revisions
    WHERE id = pointer AND item_id = target AND restaurant_id = rid AND state = 'approved' FOR SHARE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'approved_revision_rule' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER approved_revision_rule_item
  AFTER INSERT OR UPDATE OF approved_revision_id ON menu_items
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION approved_revision_rule();
CREATE CONSTRAINT TRIGGER approved_revision_rule_revision
  AFTER UPDATE OF state ON menu_item_revisions
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION approved_revision_rule();

-- Review requests (doc 05 §3.5): the Menuly team's request to the restaurant
-- to decide a set of targets. The four counts are kept in the transaction that
-- changes the targets, so the queue reads them without reading targets.
CREATE TABLE review_requests (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  title         text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100 AND title = btrim(title)),
  state         text NOT NULL DEFAULT 'draft' CHECK (state IN
                ('draft','sent_to_owner','completed','partially_completed','cancelled')),
  created_by    uuid NOT NULL REFERENCES users(id),
  assigned_to   uuid REFERENCES users(id),       -- internal owner of the follow-up (D-40 [C])
  sent_at       timestamptz,
  first_viewed_at timestamptz,
  closed_at     timestamptz,
  version       int NOT NULL DEFAULT 1,          -- optimistic concurrency (FR-4.12)
  target_count            int NOT NULL DEFAULT 0 CHECK (target_count >= 0),
  pending_count           int NOT NULL DEFAULT 0 CHECK (pending_count >= 0),
  approved_count          int NOT NULL DEFAULT 0 CHECK (approved_count >= 0),
  changes_requested_count int NOT NULL DEFAULT 0 CHECK (changes_requested_count >= 0),
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id)
);
CREATE INDEX review_requests_assigned_idx ON review_requests (assigned_to, state);

-- One row per approval decision (D-11, D-12, D-64, D-108 to D-110). Approval
-- never publishes (D-13). Append-only: no UPDATE or DELETE grant.
CREATE TABLE approvals (
  id                    uuid PRIMARY KEY,
  restaurant_id         uuid NOT NULL REFERENCES restaurants(id),
  target_type           text NOT NULL CHECK (target_type IN ('item_revision','photo_version','branding_revision','item_translation','text_translation')),
  target_id             uuid NOT NULL,
  target_content_sha256 bytea NOT NULL CHECK (octet_length(target_content_sha256) = 32),   -- the exact approved version
  approver_user_id      uuid NOT NULL REFERENCES users(id),
  approver_capacity     text NOT NULL CHECK (approver_capacity IN
                        ('restaurant_approver','menuly_language_approver','menuly_on_behalf','platform_owner_own_edit')),
  approved_at           timestamptz NOT NULL,    -- external: the time the approver agreed; otherwise the recording time
  channel               text NOT NULL CHECK (channel IN
                        ('in_app_save_and_approve','in_app_review','external_recorded','internal_on_behalf')),
  recorded_by_user_id   uuid REFERENCES users(id),       -- employee who recorded an external approval
  recorded_at           timestamptz NOT NULL DEFAULT now(),
  -- Evidence (D-108): who agreed, how, when and a note. T9 adds the screenshot.
  evidence_method             text CHECK (evidence_method IN ('whatsapp','phone','in_person','email')),
  evidence_agreed_by_user_id  uuid REFERENCES users(id),
  evidence_agreed_at          timestamptz,
  evidence_note               text CHECK (char_length(evidence_note) BETWEEN 1 AND 2000 AND evidence_note = btrim(evidence_note)),
  review_target_id      uuid,
  UNIQUE (restaurant_id, id),
  CONSTRAINT approvals_evidence_all_or_none CHECK (
    (evidence_method IS NULL) = (evidence_agreed_by_user_id IS NULL)
    AND (evidence_method IS NULL) = (evidence_agreed_at IS NULL)
    AND (evidence_method IS NULL) = (evidence_note IS NULL)),
  CONSTRAINT approvals_capacity_channel CHECK (
    (approver_capacity = 'restaurant_approver' AND channel IN ('in_app_save_and_approve','in_app_review','external_recorded'))
    OR (approver_capacity = 'menuly_on_behalf' AND channel = 'internal_on_behalf')
    OR (approver_capacity = 'platform_owner_own_edit' AND channel = 'in_app_save_and_approve')
    OR (approver_capacity = 'menuly_language_approver' AND channel = 'in_app_review')),
  -- Evidence is set exactly when the channel is external or on behalf; a
  -- Platform Owner's own edit may carry it (design note 2).
  CONSTRAINT approvals_evidence_by_channel CHECK (
    CASE WHEN channel IN ('external_recorded','internal_on_behalf') THEN evidence_method IS NOT NULL
         WHEN approver_capacity = 'platform_owner_own_edit' THEN true
         ELSE evidence_method IS NULL END),
  CONSTRAINT approvals_recorder_by_channel CHECK ((recorded_by_user_id IS NOT NULL) = (channel = 'external_recorded')),
  CONSTRAINT approvals_recorder_not_approver CHECK (recorded_by_user_id IS NULL OR recorded_by_user_id <> approver_user_id),
  CONSTRAINT approvals_language_approver_target CHECK (approver_capacity <> 'menuly_language_approver' OR target_type IN ('item_translation','text_translation'))
);
CREATE INDEX approvals_target_idx ON approvals (restaurant_id, target_type, target_id);

CREATE TABLE review_targets (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL,
  review_request_id uuid NOT NULL,
  target_type       text NOT NULL CHECK (target_type IN ('item_revision','photo_version','branding_revision','item_translation','text_translation')),
  target_id         uuid NOT NULL,
  target_content_sha256 bytea NOT NULL CHECK (octet_length(target_content_sha256) = 32),   -- exact version under review
  decision          text NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending','approved','changes_requested')),
  approval_id       uuid,                        -- set when approved
  comment           text CHECK (char_length(comment) <= 1000),
  decided_at        timestamptz,
  decided_by        uuid REFERENCES users(id),
  UNIQUE (restaurant_id, id),
  UNIQUE (review_request_id, target_type, target_id),
  FOREIGN KEY (restaurant_id, review_request_id) REFERENCES review_requests (restaurant_id, id),
  FOREIGN KEY (restaurant_id, approval_id) REFERENCES approvals (restaurant_id, id),
  CHECK (decision <> 'changes_requested' OR comment IS NOT NULL)
);
CREATE INDEX review_targets_pending_idx ON review_targets (restaurant_id, target_type, target_id) WHERE decision = 'pending';

ALTER TABLE approvals ADD FOREIGN KEY (restaurant_id, review_target_id) REFERENCES review_targets (restaurant_id, id);

-- Row-level security (doc 05 §2): tenant_isolation, migrator_all and
-- readonly_read on all four tables, and internal_read on review_requests.
-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['menu_item_revision_offers', 'review_requests', 'review_targets', 'approvals'] LOOP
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

CREATE POLICY internal_read ON review_requests FOR SELECT TO app_tenant
  USING (app_internal_user_sees(restaurant_id));

-- Grants. Approvals are append-only; offer rows are deleted and re-inserted
-- while a revision is a draft; review requests and targets change state.
-- app_public gets nothing before the public read path (T11).
GRANT SELECT, INSERT, UPDATE ON review_requests, review_targets TO app_tenant, app_platform;
GRANT SELECT, INSERT ON approvals TO app_tenant, app_platform;
GRANT SELECT, INSERT, DELETE ON menu_item_revision_offers TO app_tenant, app_platform;
GRANT SELECT ON review_requests, review_targets, approvals, menu_item_revision_offers TO app_readonly;

-- +goose Down
DROP TABLE review_targets CASCADE;
DROP TABLE approvals;
DROP TABLE review_requests;
DROP TRIGGER approved_revision_rule_revision ON menu_item_revisions;
DROP TRIGGER approved_revision_rule_item ON menu_items;
DROP FUNCTION approved_revision_rule();
DROP INDEX one_approved_revision_per_item;
DROP TABLE menu_item_revision_offers;
DROP FUNCTION revision_offer_immutable();
ALTER TABLE menu_item_revisions DROP COLUMN review_comment;
