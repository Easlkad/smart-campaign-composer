-- +goose Up
-- A part that fails lets the others go first. In the end, the people who still
-- cannot get a message are set aside, and stay here for a repair.
ALTER TABLE recipient_parts
    ADD COLUMN failures     int         NOT NULL DEFAULT 0,
    ADD COLUMN retry_at     timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN set_aside_at timestamptz,
    ADD COLUMN last_error   text;
DROP INDEX recipient_parts_order_idx;
CREATE INDEX recipient_parts_order_idx ON recipient_parts (position, id) WHERE set_aside_at IS NULL;

-- +goose Down
DROP INDEX recipient_parts_order_idx;
CREATE INDEX recipient_parts_order_idx ON recipient_parts (position, id);
ALTER TABLE recipient_parts
    DROP COLUMN last_error,
    DROP COLUMN set_aside_at,
    DROP COLUMN retry_at,
    DROP COLUMN failures;
