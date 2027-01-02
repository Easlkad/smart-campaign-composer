-- +goose Up
-- NULL means that there are none, as in every older campaign.
SET LOCAL lock_timeout = '1s';
ALTER TABLE campaigns ADD COLUMN instructions jsonb;

-- +goose Down
SET LOCAL lock_timeout = '1s';
ALTER TABLE campaigns DROP COLUMN instructions;
