-- +goose Up
-- The lock is short, because nothing is written into the rows. NULL means that
-- the campaign is from before the choice, see content.LanguagesBeforeChoice.
SET LOCAL lock_timeout = '1s';
ALTER TABLE campaigns ADD COLUMN languages text[];

-- +goose Down
SET LOCAL lock_timeout = '1s';
ALTER TABLE campaigns DROP COLUMN languages;
