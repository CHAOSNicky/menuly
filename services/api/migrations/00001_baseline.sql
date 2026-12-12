-- Baseline migration (T2). Extensions only; no application tables yet.
-- citext backs case-insensitive email addresses (doc 05 §3.1).

-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

-- +goose Down
DROP EXTENSION IF EXISTS citext;
