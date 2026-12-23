-- The dashboard language of an account: all four (D-139).
-- Expand-only (D-75): the constraint only widens.

-- +goose Up
ALTER TABLE users DROP CONSTRAINT users_ui_locale_check;
ALTER TABLE users ADD CONSTRAINT users_ui_locale_check CHECK (ui_locale IN ('en','kn','hi','ta'));

-- +goose Down
UPDATE users SET ui_locale = 'en' WHERE ui_locale IN ('hi','ta');
ALTER TABLE users DROP CONSTRAINT users_ui_locale_check;
ALTER TABLE users ADD CONSTRAINT users_ui_locale_check CHECK (ui_locale IN ('en','kn'));
