-- +goose Up
-- The angle of the second text. Empty means that there is no A/B test. It
-- belongs to the campaign, so all languages have the same one.
ALTER TABLE campaigns ADD COLUMN angle_b text NOT NULL DEFAULT ''
    CHECK (angle_b IN ('', 'benefit', 'curiosity', 'urgency', 'reminder'));

-- What was written before was the only text.
ALTER TABLE campaign_contents
    ADD COLUMN variant text NOT NULL DEFAULT 'a' CHECK (variant IN ('a', 'b')),
    DROP CONSTRAINT campaign_contents_pkey,
    ADD PRIMARY KEY (campaign_id, language, variant);
ALTER TABLE campaign_contents ALTER COLUMN variant DROP DEFAULT;

-- Like the language, it never changes after the approval.
ALTER TABLE messages ADD COLUMN variant text NOT NULL DEFAULT 'a';
ALTER TABLE messages ALTER COLUMN variant DROP DEFAULT;

-- +goose Down
-- The old version knows one text, so whoever still waits for B gets A.
ALTER TABLE messages DROP COLUMN variant;
DELETE FROM campaign_contents WHERE variant = 'b';
ALTER TABLE campaign_contents
    DROP CONSTRAINT campaign_contents_pkey,
    DROP COLUMN variant,
    ADD PRIMARY KEY (campaign_id, language);
ALTER TABLE campaigns DROP COLUMN angle_b;
