-- +goose Up
-- Campaigns take turns, so the queue is read campaign by campaign. Within one,
-- a message that was taken before still goes first.
CREATE INDEX messages_campaign_queue_idx ON messages (channel, campaign_id, (claims = 0), next_attempt_at, id) WHERE status = 'pending';
-- The new index also finds what a stop has to cancel. As long as the statistics
-- do not know a new campaign, Postgres preferred messages_open_idx for the
-- queue as well, and sorted the whole campaign for every batch.
DROP INDEX messages_queue_idx, messages_open_idx;

-- +goose Down
CREATE INDEX messages_queue_idx ON messages (channel, (claims = 0), next_attempt_at, id) WHERE status = 'pending';
CREATE INDEX messages_open_idx ON messages (campaign_id) WHERE status IN ('pending', 'sending');
DROP INDEX messages_campaign_queue_idx;
