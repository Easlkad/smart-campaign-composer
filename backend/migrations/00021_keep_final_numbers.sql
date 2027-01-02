-- +goose Up
-- The numbers of a finished campaign, for the list. They are missing while the
-- campaign runs, and may always be removed: a worker counts again.
ALTER TABLE campaigns
    ADD COLUMN final_messages int,
    ADD COLUMN final_sent     int,
    ADD CONSTRAINT campaigns_final_numbers_check CHECK (
        (final_messages IS NULL) = (final_sent IS NULL) AND final_sent BETWEEN 0 AND final_messages
    );
CREATE INDEX campaigns_uncounted_idx ON campaigns (id) WHERE approved_at IS NOT NULL AND final_messages IS NULL;

-- +goose Down
DROP INDEX campaigns_uncounted_idx;
ALTER TABLE campaigns
    DROP CONSTRAINT campaigns_final_numbers_check,
    DROP COLUMN final_sent,
    DROP COLUMN final_messages;
