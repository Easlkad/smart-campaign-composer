-- +goose NO TRANSACTION
-- Like 00024, this goes on where it was interrupted when it is run again.

-- +goose Up
SET lock_timeout = '1s';
-- When the last message of a finished campaign was closed. It comes and goes
-- with the final numbers.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS final_at timestamptz;
RESET lock_timeout;

-- +goose StatementBegin
DO $$
DECLARE
    part uuid[];
    place uuid := '00000000-0000-0000-0000-000000000000';
BEGIN
    LOOP
        SELECT array_agg(id ORDER BY id) INTO part FROM (
            SELECT id FROM campaigns WHERE id > place AND final_messages > 0 AND final_at IS NULL ORDER BY id LIMIT 100
        ) finished;
        EXIT WHEN part IS NULL;
        UPDATE campaigns SET final_at = (SELECT max(finished_at) FROM messages WHERE campaign_id = campaigns.id)
        WHERE id = ANY(part) AND final_messages IS NOT NULL;
        COMMIT;
        place := part[cardinality(part)];
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET lock_timeout = '1s';
ALTER TABLE campaigns DROP COLUMN IF EXISTS final_at;
RESET lock_timeout;
