-- +goose NO TRANSACTION
-- Like 00024, this can be run again after an interruption.

-- +goose Up
SET lock_timeout = '1s';

-- What Claude has proposed for an instruction. Accepting copies it into the
-- campaign. Everything here is temporary and may be deleted at any time.
CREATE TABLE IF NOT EXISTS campaign_proposals (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    campaign_id uuid        NOT NULL REFERENCES campaigns (id),
    -- The version of the campaign that it was made from.
    version     integer     NOT NULL,
    draft       jsonb       NOT NULL,
    instructed  jsonb       NOT NULL,
    created_by  uuid        NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS campaign_proposals_age_idx ON campaign_proposals (created_at);

-- Both changes are one statement, so no moment is without a check. NOT VALID
-- keeps the lock short, and reading the old events does not stop new ones.
ALTER TABLE campaign_events
    DROP CONSTRAINT IF EXISTS campaign_events_kind_check,
    DROP CONSTRAINT IF EXISTS campaign_events_instructed_check,
    ADD CONSTRAINT campaign_events_kind_check CHECK (kind IN ('created', 'edited', 'restored', 'instructed', 'approval_requested',
        'request_ended', 'approved', 'scheduled', 'cancelled', 'stopped', 'declined', 'tracking_started')) NOT VALID,
    ADD CONSTRAINT campaign_events_instructed_check CHECK (kind <> 'instructed' OR draft IS NOT NULL) NOT VALID;
ALTER TABLE campaign_events VALIDATE CONSTRAINT campaign_events_kind_check;
ALTER TABLE campaign_events VALIDATE CONSTRAINT campaign_events_instructed_check;
RESET lock_timeout;

-- +goose Down
SET lock_timeout = '1s';
DROP TABLE IF EXISTS campaign_proposals;
-- The history cannot be changed, so events of the new kind stay. NOT VALID
-- accepts them, and refuses only new ones.
ALTER TABLE campaign_events
    DROP CONSTRAINT IF EXISTS campaign_events_kind_check,
    DROP CONSTRAINT IF EXISTS campaign_events_instructed_check,
    ADD CONSTRAINT campaign_events_kind_check CHECK (kind IN ('created', 'edited', 'restored', 'approval_requested', 'request_ended',
        'approved', 'scheduled', 'cancelled', 'stopped', 'declined', 'tracking_started')) NOT VALID;
RESET lock_timeout;
