-- +goose Up
-- A missing row means the customer never gave consent for that channel.
CREATE TABLE channel_consents (
    customer_id  uuid        NOT NULL REFERENCES customers (id),
    channel      text        NOT NULL CHECK (channel IN ('sms', 'email')),
    granted      boolean     NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (customer_id, channel)
);

-- +goose Down
DROP TABLE channel_consents;
