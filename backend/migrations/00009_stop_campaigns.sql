-- +goose Up
-- A stopped campaign sends nothing anymore. Its waiting messages are cancelled
-- afterwards in small steps, until stop_completed_at says that none is left.
ALTER TABLE campaigns
    ADD COLUMN stopped_at        timestamptz,
    ADD COLUMN stop_completed_at timestamptz;

CREATE INDEX campaigns_stopping_idx ON campaigns (stopped_at) WHERE stopped_at IS NOT NULL AND stop_completed_at IS NULL;
-- Without it, every step would read the finished messages of the campaign again.
CREATE INDEX messages_open_idx ON messages (campaign_id) WHERE status IN ('pending', 'sending');

-- +goose Down
DROP INDEX messages_open_idx, campaigns_stopping_idx;
ALTER TABLE campaigns DROP COLUMN stop_completed_at, DROP COLUMN stopped_at;
