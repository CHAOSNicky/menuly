-- Queries of the menuimport package (doc 05 §3.7). The worker (app_platform)
-- bypasses row security, so every statement names the restaurant.

-- name: LockPageLimit :exec
-- One start, retry or send at a time per restaurant counts its pages.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 0));

-- name: PagesSentSince :one
SELECT coalesce(sum(pages), 0)::int
FROM ai_runs
WHERE restaurant_id = @restaurant_id AND purpose = 'extraction' AND started_at >= @since;

-- name: OwnCharactersSince :one
-- Characters of the restaurant's own uploads sent for translating (D-202).
SELECT coalesce(sum((a.input_ref->>'characters')::int), 0)::bigint
FROM ai_runs a
JOIN menu_imports i ON i.restaurant_id = a.restaurant_id AND i.id::text = a.input_ref->>'import_id'
WHERE a.restaurant_id = @restaurant_id AND a.purpose = 'translation' AND a.started_at >= @since
  AND i.side = 'restaurant';

-- name: PagesWaiting :one
-- Pages of imports being read that are not sent yet.
SELECT count(*)::int
FROM menu_import_pages p
JOIN menu_imports i ON i.restaurant_id = p.restaurant_id AND i.id = p.import_id
WHERE p.restaurant_id = @restaurant_id AND p.state = 'pending' AND i.state IN ('uploaded','reading');

-- name: InsertImport :exec
INSERT INTO menu_imports (id, restaurant_id, side, locales, created_by, created_at)
VALUES (@id, @restaurant_id, @side, @locales, @created_by, @created_at);

-- name: InsertSource :exec
INSERT INTO menu_import_sources (restaurant_id, import_id, asset_id, sort_order)
VALUES (@restaurant_id, @import_id, @asset_id, @sort_order);

-- name: InsertImportPage :exec
INSERT INTO menu_import_pages (restaurant_id, import_id, seq, asset_id, page_no)
VALUES (@restaurant_id, @import_id, @seq, @asset_id, @page_no);

-- name: ListImports :many
SELECT i.id, i.state, i.locales, i.created_at,
       count(p.seq)::int AS pages, count(p.seq) FILTER (WHERE p.state = 'failed')::int AS pages_failed
FROM menu_imports i
JOIN menu_import_pages p ON p.restaurant_id = i.restaurant_id AND p.import_id = i.id
WHERE i.restaurant_id = @restaurant_id AND i.side = @side
GROUP BY i.id
ORDER BY i.created_at DESC, i.id DESC
LIMIT 50;

-- name: GetImport :one
-- A person of one side does not find the other's upload; a job names no side.
SELECT id, side, state, locales, created_at, translate_until, translate_error FROM menu_imports
WHERE restaurant_id = @restaurant_id AND id = @id
  AND (sqlc.narg(side)::text IS NULL OR side = sqlc.narg(side)::text);

-- name: ImportForUpdate :one
SELECT id, side, state, locales, created_at, translate_until, translate_error FROM menu_imports
WHERE restaurant_id = @restaurant_id AND id = @id
  AND (sqlc.narg(side)::text IS NULL OR side = sqlc.narg(side)::text)
FOR UPDATE;

-- name: SetImportState :exec
UPDATE menu_imports SET state = @state WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ImportPages :many
SELECT seq, asset_id, page_no, state, error FROM menu_import_pages
WHERE restaurant_id = @restaurant_id AND import_id = @import_id
ORDER BY seq;

-- name: NextPendingPage :one
SELECT seq, asset_id, page_no FROM menu_import_pages
WHERE restaurant_id = @restaurant_id AND import_id = @import_id AND state = 'pending'
ORDER BY seq
LIMIT 1;

-- name: SetPageState :execrows
-- Only a waiting page changes, so a repeated job writes nothing twice.
UPDATE menu_import_pages SET state = @state, error = @error
WHERE restaurant_id = @restaurant_id AND import_id = @import_id AND seq = @seq AND state = 'pending';

-- name: RetryFailedPages :execrows
UPDATE menu_import_pages SET state = 'pending', error = NULL
WHERE restaurant_id = @restaurant_id AND import_id = @import_id AND state = 'failed';

-- name: InsertRun :exec
INSERT INTO ai_runs (id, restaurant_id, purpose, provider, model, prompt_version, input_ref, pages, started_at)
VALUES (@id, @restaurant_id, @purpose, @provider, @model, @prompt_version, @input_ref, @pages, @started_at);

-- name: FinishRun :exec
UPDATE ai_runs
SET finished_at = @finished_at::timestamptz, provider_job_id = @provider_job_id, raw_output = @raw_output, error = @error
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: InsertRow :exec
INSERT INTO menu_import_rows (id, restaurant_id, import_id, ai_run_id, kind, parent_row_id, sort_order, page_seq,
  source_ref, flags, price_mode, prices, price_printed, price_confidence, double_of)
VALUES (@id, @restaurant_id, @import_id, @ai_run_id, @kind, @parent_row_id, @sort_order, @page_seq,
  @source_ref, @flags, @price_mode, @prices, @price_printed, @price_confidence, @double_of);

-- name: InsertText :exec
INSERT INTO menu_import_texts (restaurant_id, row_id, field, position, locale, text, origin, made_from, confidence, box)
VALUES (@restaurant_id, @row_id, @field, @position, @locale, @text, @origin, @made_from, @confidence, @box)
ON CONFLICT (row_id, field, position, locale) DO NOTHING;

-- name: LastCategoryBefore :one
-- The section that a page without a heading continues.
SELECT id FROM menu_import_rows
WHERE restaurant_id = @restaurant_id AND import_id = @import_id AND kind = 'category' AND page_seq < @page_seq::int
ORDER BY sort_order DESC
LIMIT 1;

-- name: ImportRows :many
SELECT id, kind, parent_row_id, page_seq, source_ref, flags, price_mode, prices, price_printed, price_confidence,
       double_of, review_state, version, corrected, sort_order, dietary
FROM menu_import_rows
WHERE restaurant_id = @restaurant_id AND import_id = @import_id
ORDER BY sort_order, id;

-- name: ImportTexts :many
SELECT t.row_id, t.field, t.position, t.locale, t.text, t.origin, t.made_from, t.confidence, t.box, t.state
FROM menu_import_texts t
JOIN menu_import_rows r ON r.restaurant_id = t.restaurant_id AND r.id = t.row_id
WHERE t.restaurant_id = @restaurant_id AND r.import_id = @import_id
ORDER BY t.row_id, t.field, t.position, t.locale;

-- name: ReadDishNames :many
-- The dishes already read by this import, to mark a possible double.
SELECT r.id AS row_id, t.text
FROM menu_import_texts t
JOIN menu_import_rows r ON r.restaurant_id = t.restaurant_id AND r.id = t.row_id
WHERE t.restaurant_id = @restaurant_id AND r.import_id = @import_id AND r.kind = 'item' AND t.field = 'name'
ORDER BY r.sort_order;

-- name: SetTranslating :exec
UPDATE menu_imports SET translate_until = @translate_until, translate_error = @translate_error
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: UpdateRow :exec
UPDATE menu_import_rows
SET parent_row_id = @parent_row_id, price_mode = @price_mode, prices = @prices, review_state = @review_state,
    corrected = @corrected, dietary = @dietary, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ReopenRow :exec
-- A new draft on a row asks for a person again (D-145).
UPDATE menu_import_rows SET review_state = 'pending', version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: PutText :exec
-- A text a person wrote. The place on the page stays.
INSERT INTO menu_import_texts (restaurant_id, row_id, field, position, locale, text, origin)
VALUES (@restaurant_id, @row_id, @field, @position, @locale, @text, 'human')
ON CONFLICT (row_id, field, position, locale)
DO UPDATE SET text = excluded.text, origin = 'human', made_from = NULL, confidence = NULL, state = 'pending';

-- name: DeleteText :exec
DELETE FROM menu_import_texts
WHERE restaurant_id = @restaurant_id AND row_id = @row_id AND field = @field AND position = @position AND locale = @locale;

-- name: AcceptTexts :exec
UPDATE menu_import_texts SET state = 'accepted' WHERE restaurant_id = @restaurant_id AND row_id = @row_id;

-- name: SetRowApplied :exec
-- What the row became, so that it is added once.
UPDATE menu_import_rows SET applied_entity_id = @applied_entity_id
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetImportApplied :exec
UPDATE menu_imports SET state = 'applied', applied_at = @applied_at, applied_by = @applied_by
WHERE restaurant_id = @restaurant_id AND id = @id;
