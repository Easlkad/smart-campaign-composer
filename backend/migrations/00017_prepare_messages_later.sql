-- +goose Up
-- The recipients of an approved campaign, until the workers have turned them
-- into messages. All of a part share the channel and the text.
CREATE TABLE recipient_parts (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    campaign_id  uuid   NOT NULL REFERENCES campaigns (id),
    channel      text   NOT NULL CHECK (channel IN ('sms', 'email')),
    language     text   NOT NULL,
    variant      text   NOT NULL,
    position     int    NOT NULL,
    customer_ids uuid[] NOT NULL,
    size         int    NOT NULL GENERATED ALWAYS AS (cardinality(customer_ids)) STORED
);
CREATE INDEX recipient_parts_order_idx ON recipient_parts (position, id);

-- +goose Down
-- Nobody who was approved may get lost, so what is left becomes messages now.
INSERT INTO messages (campaign_id, customer_id, channel, language, variant, next_attempt_at, status, reason, finished_at)
SELECT part.campaign_id, customer.id, part.channel, part.language, part.variant,
    coalesce(campaign.scheduled_at, campaign.approved_at),
    CASE WHEN campaign.stopped_at IS NULL THEN 'pending' ELSE 'skipped' END,
    CASE WHEN campaign.stopped_at IS NOT NULL THEN 'campaign_stopped' END,
    CASE WHEN campaign.stopped_at IS NOT NULL THEN now() END
FROM recipient_parts part
JOIN campaigns campaign ON campaign.id = part.campaign_id
CROSS JOIN LATERAL unnest(part.customer_ids) AS recipient (id)
JOIN customers customer ON customer.id = recipient.id;
DROP TABLE recipient_parts;
