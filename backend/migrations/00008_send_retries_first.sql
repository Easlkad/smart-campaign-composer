-- +goose Up
-- Retries come before new messages. Ordered by time alone, a retry would wait
-- behind every message of its campaign, which all are due since the approval.
CREATE INDEX messages_queue_idx ON messages (channel, (claims = 0), next_attempt_at, id) WHERE status = 'pending';
DROP INDEX messages_ready_idx;

-- +goose Down
CREATE INDEX messages_ready_idx ON messages (channel, next_attempt_at, id) WHERE status = 'pending';
DROP INDEX messages_queue_idx;
