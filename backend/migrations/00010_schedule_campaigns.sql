-- +goose Up
-- When the first message may be sent. Null means right after the approval.
ALTER TABLE campaigns ADD COLUMN scheduled_at timestamptz;

-- +goose Down
ALTER TABLE campaigns DROP COLUMN scheduled_at;
