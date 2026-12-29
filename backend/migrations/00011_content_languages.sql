-- +goose Up
-- A two-letter code such as "tr". Null means that nobody knows the language.
-- That is the honest answer for the customers who are already here: they get
-- the main language of a campaign, as before.
ALTER TABLE customers ADD COLUMN language text CHECK (language ~ '^[a-z]{2}$');

-- The main language is the one of the brief. Older campaigns did not record
-- it. Their only text goes to everybody, whatever its language is called.
ALTER TABLE campaigns
    ADD COLUMN language           text   NOT NULL DEFAULT 'tr' CHECK (language ~ '^[a-z]{2}$'),
    -- Languages whose text was missing at the approval. Whoever approved the
    -- campaign has agreed to send the main language instead.
    ADD COLUMN fallbacks_accepted text[] NOT NULL DEFAULT '{}';
ALTER TABLE campaigns ALTER COLUMN language DROP DEFAULT;

-- The version of the campaign covers its texts too.
CREATE TABLE campaign_contents (
    campaign_id    uuid NOT NULL REFERENCES campaigns (id),
    language       text NOT NULL CHECK (language ~ '^[a-z]{2}$'),
    sms            text NOT NULL,
    email_subject  text NOT NULL,
    email_body     text NOT NULL,
    PRIMARY KEY (campaign_id, language)
);
INSERT INTO campaign_contents (campaign_id, language, sms, email_subject, email_body)
SELECT id, language, sms, email_subject, email_body FROM campaigns;
ALTER TABLE campaigns DROP COLUMN sms, DROP COLUMN email_subject, DROP COLUMN email_body;

-- The language of the text, not of the customer. It never changes, so that a
-- retry sends the same text.
ALTER TABLE messages ADD COLUMN language text NOT NULL DEFAULT 'tr';
ALTER TABLE messages ALTER COLUMN language DROP DEFAULT;

-- +goose Down
-- Only one text per campaign fits into the old table: the main one, if any.
ALTER TABLE messages DROP COLUMN language;
ALTER TABLE campaigns
    ADD COLUMN sms           text NOT NULL DEFAULT '',
    ADD COLUMN email_subject text NOT NULL DEFAULT '',
    ADD COLUMN email_body    text NOT NULL DEFAULT '';
UPDATE campaigns c SET sms = t.sms, email_subject = t.email_subject, email_body = t.email_body
FROM (
    SELECT DISTINCT ON (t.campaign_id) t.*
    FROM campaign_contents t JOIN campaigns c ON c.id = t.campaign_id
    ORDER BY t.campaign_id, t.language <> c.language, t.language
) t WHERE t.campaign_id = c.id;
ALTER TABLE campaigns
    ALTER COLUMN sms DROP DEFAULT, ALTER COLUMN email_subject DROP DEFAULT, ALTER COLUMN email_body DROP DEFAULT,
    DROP COLUMN fallbacks_accepted, DROP COLUMN language;
DROP TABLE campaign_contents;
ALTER TABLE customers DROP COLUMN language;
