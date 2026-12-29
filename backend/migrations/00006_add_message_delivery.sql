-- +goose Up
-- A worker that takes a message sets it to "sending" until its lease ends.
-- "unknown" means that nobody can tell whether the message was delivered.
ALTER TABLE messages
    DROP CONSTRAINT messages_status_check,
    ADD CONSTRAINT messages_status_check
        CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'skipped', 'unknown')),
    ADD COLUMN next_attempt_at   timestamptz NOT NULL DEFAULT now(),
    -- Counts how often a worker took the message. A result is only accepted
    -- from the worker that took it last.
    ADD COLUMN claims            integer     NOT NULL DEFAULT 0,
    -- Counts the failures that were the message's own chance to be sent.
    ADD COLUMN attempts          integer     NOT NULL DEFAULT 0,
    ADD COLUMN first_attempt_at  timestamptz,
    ADD COLUMN lease_until       timestamptz,
    ADD COLUMN finished_at       timestamptz,
    -- Why the message was not sent, or why it is being sent again.
    ADD COLUMN reason            text;

CREATE INDEX messages_ready_idx ON messages (channel, next_attempt_at, id) WHERE status = 'pending';
CREATE INDEX messages_lease_idx ON messages (lease_until) WHERE status = 'sending';

-- +goose Down
DROP INDEX messages_lease_idx, messages_ready_idx;
UPDATE messages SET status = 'pending' WHERE status = 'sending';
UPDATE messages SET status = 'failed' WHERE status = 'unknown';
ALTER TABLE messages
    DROP COLUMN reason,
    DROP COLUMN finished_at,
    DROP COLUMN lease_until,
    DROP COLUMN first_attempt_at,
    DROP COLUMN attempts,
    DROP COLUMN claims,
    DROP COLUMN next_attempt_at,
    DROP CONSTRAINT messages_status_check,
    ADD CONSTRAINT messages_status_check CHECK (status IN ('pending', 'sent', 'failed', 'skipped'));
