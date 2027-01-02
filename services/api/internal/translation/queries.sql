-- Queries of the translation package (T8a, doc 05 §3.4). The package reads the
-- approved English it translates from the catalog's tables (doc 03 §5).

-- name: EnabledLocales :one
-- The languages the restaurant's menu shows (D-120).
SELECT enabled_locales FROM restaurants WHERE id = @id;

-- name: EnabledLocalesForUpdate :one
SELECT enabled_locales FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

-- name: SetEnabledLocales :exec
UPDATE restaurants SET enabled_locales = @enabled_locales::text[] WHERE id = @id;

-- name: ItemSources :many
-- The English of every unarchived item that has one: its approved version, or
-- with drafts (in onboarding, D-161) the open version when there is one.
SELECT i.id, r.name_en, r.description_en, r.ingredients_en, r.portion_en
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = coalesce(CASE WHEN @drafts::boolean THEN (
    SELECT o.id FROM menu_item_revisions o
    WHERE o.restaurant_id = i.restaurant_id AND o.item_id = i.id
      AND o.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested')) END, i.approved_revision_id)
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL;

-- name: RestaurantSource :many
-- The English of the restaurant itself, from its branding: with drafts (in
-- onboarding) the open version when there is one, else the approved one. No
-- row: it has no branding, so nothing of it is translated.
SELECT display_name, description_en, slogan_en
FROM branding_revisions
WHERE restaurant_id = @restaurant_id
  AND (state = 'approved' OR (@drafts::boolean AND state IN ('waiting', 'changes_requested')))
ORDER BY (state = 'approved')
LIMIT 1;

-- name: CategorySources :many
SELECT id, name_en FROM menu_categories WHERE restaurant_id = @restaurant_id AND archived_at IS NULL;

-- name: LabelSources :many
-- The distinct custom price labels of the unarchived items.
SELECT DISTINCT p.label_custom::text AS label
FROM menu_item_price_entries p
JOIN menu_items i ON i.restaurant_id = p.restaurant_id AND i.id = p.item_id
WHERE p.restaurant_id = @restaurant_id AND p.label_custom IS NOT NULL AND i.archived_at IS NULL
ORDER BY label;

-- name: CurrentTranslations :many
-- The open and the live rows of every subject and locale.
SELECT locale, subject_type, subject_key::text AS subject_key, state, source_sha256
FROM translations
WHERE restaurant_id = @restaurant_id AND state IN ('draft','checked','awaiting_approval','changes_requested','approved','outdated');

-- name: LockMenuForShare :many
-- Keeps the categories' order as it is: a category reorder locks this row and
-- then the categories in another order than by ID.
SELECT id FROM menus WHERE restaurant_id = @restaurant_id AND is_default FOR SHARE;

-- name: ItemCategories :many
SELECT DISTINCT category_id FROM menu_items WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: LockCategories :many
SELECT id FROM menu_categories
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]) AND archived_at IS NULL
ORDER BY id
FOR UPDATE;

-- name: LockItems :many
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]) AND archived_at IS NULL
ORDER BY id
FOR NO KEY UPDATE;

-- name: ItemsByID :many
-- Unarchived items with their English, chosen as in ItemSources; the English is
-- NULL for an item without one.
SELECT i.id, r.id AS revision_id, r.name_en, r.description_en, r.ingredients_en, r.portion_en
FROM menu_items i
LEFT JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = coalesce(CASE WHEN @drafts::boolean THEN (
    SELECT o.id FROM menu_item_revisions o
    WHERE o.restaurant_id = i.restaurant_id AND o.item_id = i.id
      AND o.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested')) END, i.approved_revision_id)
WHERE i.restaurant_id = @restaurant_id AND i.id = ANY(@ids::uuid[]) AND i.archived_at IS NULL;

-- name: CategoriesByID :many
SELECT id, name_en FROM menu_categories
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]) AND archived_at IS NULL;

-- name: LabelsInUse :many
SELECT DISTINCT p.label_custom::text AS label
FROM menu_item_price_entries p
JOIN menu_items i ON i.restaurant_id = p.restaurant_id AND i.id = p.item_id
WHERE p.restaurant_id = @restaurant_id AND p.label_custom = ANY(@labels::text[]) AND i.archived_at IS NULL;

-- name: ApprovedLabelTexts :many
-- The approved translations of price labels, by the label and its language.
SELECT id, content_sha256
FROM translations
WHERE restaurant_id = @restaurant_id AND subject_type = 'price_label_custom' AND label_text = ANY(@labels::text[])
  AND state = 'approved'
ORDER BY id;

-- name: SheetMenu :many
-- The unarchived categories with their unarchived items, in menu order.
SELECT c.id AS category_id, c.name_en AS category_name, i.id AS item_id, r.name_en, r.description_en, r.ingredients_en, r.portion_en
FROM menu_categories c
LEFT JOIN menu_items i ON i.restaurant_id = c.restaurant_id AND i.category_id = c.id AND i.archived_at IS NULL
LEFT JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = coalesce(CASE WHEN @drafts::boolean THEN (
    SELECT o.id FROM menu_item_revisions o
    WHERE o.restaurant_id = i.restaurant_id AND o.item_id = i.id
      AND o.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested')) END, i.approved_revision_id)
WHERE c.restaurant_id = @restaurant_id AND c.archived_at IS NULL
ORDER BY c.sort_order, c.id, i.sort_order, i.id;

-- name: SheetTranslations :many
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND locale = @locale
  AND state IN ('draft','checked','awaiting_approval','changes_requested','approved','outdated');

-- name: OpenTranslation :one
-- The open row of a subject, locked until the transaction ends.
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND subject_type = @subject_type AND subject_key = @subject_key::text AND locale = @locale
  AND state IN ('draft','checked','awaiting_approval','changes_requested')
FOR UPDATE;

-- name: LiveTranslation :one
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND subject_type = @subject_type AND subject_key = @subject_key::text AND locale = @locale
  AND state IN ('approved','outdated')
FOR UPDATE;

-- name: TranslationsByID :many
SELECT * FROM translations WHERE restaurant_id = @restaurant_id AND locale = @locale AND id = ANY(@ids::uuid[]);

-- name: LockTranslations :many
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND locale = @locale AND id = ANY(@ids::uuid[])
ORDER BY id
FOR UPDATE;

-- name: InsertTranslation :one
INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, category_id, label_text, source_revision_id, source_sha256,
  name, description, ingredients, portion, origin, content_sha256, state, editors, checked_by, checked_at, created_by, created_at, updated_at)
VALUES (@id, @restaurant_id, @locale, @subject_type, @item_id, @category_id, @label_text, @source_revision_id, @source_sha256,
  @name, @description, @ingredients, @portion, @origin, @content_sha256, @state, @editors, @checked_by, @checked_at, @created_by, @now, @now)
RETURNING *;

-- name: UpdateDraft :one
-- New text of a row that was never sent: it is a draft again, unchecked.
UPDATE translations
SET name = @name, description = @description, ingredients = @ingredients, portion = @portion, source_revision_id = @source_revision_id,
  source_sha256 = @source_sha256, content_sha256 = @content_sha256, editors = @editors, origin = 'human', state = 'draft',
  checked_by = NULL, checked_at = NULL, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING *;

-- name: SetTranslationState :exec
UPDATE translations SET state = @state, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: MarkChecked :exec
UPDATE translations SET state = 'checked', checked_by = @checked_by, checked_at = @now, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: MarkApproved :exec
-- An approval is also the check of a text that was not checked before (D-112).
UPDATE translations
SET state = 'approved', checked_by = coalesce(checked_by, @approver), checked_at = coalesce(checked_at, @now), updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: InsertTranslationApproval :exec
INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at, channel,
                       recorded_at, evidence_method, evidence_agreed_by_user_id, evidence_agreed_at, evidence_note, review_target_id, change_request_id)
VALUES (@id, @restaurant_id, @target_type, @target_id, @target_content_sha256, @approver_user_id, @approver_capacity, @approved_at, @channel,
        @now, @evidence_method, @evidence_agreed_by_user_id, @evidence_agreed_at, @evidence_note, @review_target_id, @change_request_id);

-- name: TranslationsOfOtherSource :many
-- The rows of a subject that an English change moves (every language): the
-- approved, checked and waiting ones written for other words.
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND subject_type = @subject_type AND subject_key = @subject_key::text
  AND state IN ('approved','checked','awaiting_approval') AND source_sha256 <> @source_sha256
ORDER BY id
FOR UPDATE;

-- name: CheckedOfOtherSource :many
-- The checked rows of a subject written for other English than source.
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND subject_type = @subject_type AND subject_key = @subject_key::text
  AND state = 'checked' AND source_sha256 <> @source_sha256
ORDER BY id
FOR UPDATE;

-- name: ReturnTranslationToDraft :exec
-- The English changed: the check no longer holds.
UPDATE translations SET state = 'draft', checked_by = NULL, checked_at = NULL, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: AwaitingOfSubject :many
SELECT id FROM translations
WHERE restaurant_id = @restaurant_id AND subject_type = @subject_type AND subject_key = @subject_key::text AND state = 'awaiting_approval'
ORDER BY id;

-- name: ApprovedTranslations :many
SELECT * FROM translations WHERE restaurant_id = @restaurant_id AND state = 'approved' ORDER BY id;

-- name: LockTranslationByID :one
SELECT * FROM translations WHERE restaurant_id = @restaurant_id AND id = @id FOR UPDATE;

-- name: TranslationRows :many
-- Rows of any language, in no order.
SELECT * FROM translations WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: LockTranslationRows :many
SELECT * FROM translations WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[])
ORDER BY id
FOR UPDATE;

-- name: MarkSent :exec
-- submitted_at is the first send: the text never changes after it.
UPDATE translations
SET state = 'awaiting_approval', submitted_at = coalesce(submitted_at, @now), updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: MarkChangesRequested :exec
UPDATE translations
SET state = 'changes_requested', review_comment = @comment::text, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LiveOfSubjects :many
-- The approved and outdated rows of one language.
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND locale = @locale AND state IN ('approved','outdated') AND subject_key = ANY(@subject_keys::text[]);

-- name: VocabularyRows :many
-- Every label of every term in use, the English one included.
SELECT t.kind, t.code, l.locale, l.label, (l.reviewed_at IS NOT NULL)::boolean AS approved
FROM vocab_terms t
JOIN vocab_labels l ON l.kind = t.kind AND l.code = t.code
WHERE t.active
ORDER BY t.kind, t.sort_order, t.code, l.locale;

-- name: LockVocabularyLabels :many
-- The labels of one language, locked until the approval commits.
SELECT kind, code, label
FROM vocab_labels
WHERE locale = @locale
ORDER BY kind, code
FOR UPDATE;

-- name: ApproveVocabularyLabel :execrows
UPDATE vocab_labels
SET label = @label, reviewed_by = @reviewed_by, reviewed_at = @now
WHERE kind = @kind AND code = @code AND locale = @locale;

-- name: DishTranslationNames :many
SELECT i.id AS item_id, t.name
FROM menu_items i
JOIN translations t ON t.restaurant_id = i.restaurant_id AND t.item_id = i.id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL AND t.name IS NOT NULL
  AND t.state NOT IN ('superseded','discarded')
ORDER BY i.sort_order, i.id;

-- name: OpenAndApproved :many
-- Every row that is open or approved, for the approval of the whole menu.
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND state IN ('draft','checked','awaiting_approval','changes_requested','approved')
ORDER BY id;

-- name: HasTranslation :one
-- Whether the subject has an open or live row in the language.
SELECT EXISTS (
  SELECT 1 FROM translations
  WHERE restaurant_id = @restaurant_id AND subject_type = @subject_type AND subject_key = @subject_key AND locale = @locale
    AND state IN ('draft','checked','awaiting_approval','changes_requested','approved','outdated'));

-- name: EverApproved :many
-- Every translation of these languages that was ever approved, the latest
-- approval last (D-197).
SELECT t.* FROM translations t
JOIN approvals a ON a.restaurant_id = t.restaurant_id AND a.target_id = t.id
  AND a.target_type IN ('item_translation','text_translation')
WHERE t.restaurant_id = @restaurant_id AND t.locale = ANY(@locales::text[])
ORDER BY a.approved_at, a.recorded_at, t.id;

-- name: LiveTranslations :many
-- The live row of every subject and language, locked.
SELECT * FROM translations
WHERE restaurant_id = @restaurant_id AND state IN ('approved','outdated')
ORDER BY id
FOR UPDATE;
