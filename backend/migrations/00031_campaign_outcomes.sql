-- +goose NO TRANSACTION
-- Like 00024, this goes on where it was interrupted when it is run again. The
-- workers count the campaigns from before this.

-- +goose Up
-- What became of the messages, for the reports. Messages that are still waiting
-- are not in here.
CREATE TABLE IF NOT EXISTS campaign_outcomes (
    campaign_id uuid   NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    -- By Turkish time.
    day         date   NOT NULL,
    channel     text   NOT NULL CHECK (channel IN ('sms', 'email')),
    outcome     text   NOT NULL CHECK (outcome IN ('sent', 'cancelled', 'failed', 'skipped', 'unknown')),
    reason      text   NOT NULL,
    count       bigint NOT NULL CHECK (count > 0),
    PRIMARY KEY (campaign_id, day, channel, outcome, reason)
);
CREATE INDEX IF NOT EXISTS campaign_outcomes_day_idx ON campaign_outcomes (day);

-- When the messages of a campaign were counted, and how many were still waiting.
CREATE TABLE IF NOT EXISTS campaign_counts (
    campaign_id   uuid        PRIMARY KEY REFERENCES campaigns (id) ON DELETE CASCADE,
    counted_at    timestamptz NOT NULL,
    waiting_sms   bigint      NOT NULL CHECK (waiting_sms >= 0),
    waiting_email bigint      NOT NULL CHECK (waiting_email >= 0)
);

-- The workers take turns: whoever moves the time of the only row does the count.
CREATE TABLE IF NOT EXISTS outcome_rounds (
    only_row boolean     PRIMARY KEY DEFAULT true CHECK (only_row),
    due_at   timestamptz NOT NULL DEFAULT now()
);
INSERT INTO outcome_rounds DEFAULT VALUES ON CONFLICT DO NOTHING;

SET lock_timeout = '1s';
-- Whether the outcomes were counted after the final numbers. It goes with them.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS outcomes_final boolean NOT NULL DEFAULT false;
RESET lock_timeout;

-- See 00020 for CONCURRENTLY, and for why the index is dropped first.
DROP INDEX CONCURRENTLY IF EXISTS campaigns_outcomes_open_idx;
CREATE INDEX CONCURRENTLY campaigns_outcomes_open_idx ON campaigns (id) WHERE approved_at IS NOT NULL AND NOT outcomes_final;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS campaigns_outcomes_open_idx;
SET lock_timeout = '1s';
ALTER TABLE campaigns DROP COLUMN IF EXISTS outcomes_final;
RESET lock_timeout;
DROP TABLE IF EXISTS outcome_rounds, campaign_counts, campaign_outcomes;
