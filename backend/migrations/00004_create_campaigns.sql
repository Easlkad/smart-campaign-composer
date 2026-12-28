-- +goose Up
-- A campaign is a draft until it is approved. Every edit raises the version,
-- and an approval names the version that the marketer has seen.
CREATE TABLE campaigns (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    brief          text        NOT NULL,
    rule           jsonb       NOT NULL,
    sms            text        NOT NULL,
    email_subject  text        NOT NULL,
    email_body     text        NOT NULL,
    version        integer     NOT NULL DEFAULT 1,
    created_at     timestamptz NOT NULL DEFAULT now(),
    approved_at    timestamptz
);

-- The queue. The unique constraint is the last line of defence against
-- sending a campaign to the same person twice.
CREATE TABLE messages (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    campaign_id  uuid        NOT NULL REFERENCES campaigns (id),
    customer_id  uuid        NOT NULL REFERENCES customers (id),
    channel      text        NOT NULL CHECK (channel IN ('sms', 'email')),
    status       text        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sent', 'failed', 'skipped')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, customer_id, channel)
);

-- +goose Down
DROP TABLE messages, campaigns;
