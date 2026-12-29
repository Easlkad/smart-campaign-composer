-- +goose Up
-- Each part now says why it is unsupported and what that does to the
-- audience, in the shape of segment.Gap. Nobody knows this for older ones.
ALTER TABLE campaigns
    ADD COLUMN gaps jsonb NOT NULL DEFAULT '[]',
    -- Whoever approved the campaign has accepted its gaps.
    ADD COLUMN gaps_accepted boolean NOT NULL DEFAULT false;
UPDATE campaigns SET gaps = (
    SELECT jsonb_agg(jsonb_build_object('quote', part, 'reason', 'not_selectable', 'replaced_by', NULL, 'effect', 'unclear'))
    FROM unnest(unsupported) part
) WHERE unsupported <> '{}';
ALTER TABLE campaigns DROP COLUMN unsupported;
ALTER TABLE campaigns RENAME COLUMN gaps TO unsupported;
ALTER TABLE campaigns ALTER COLUMN unsupported DROP DEFAULT;

-- +goose Down
ALTER TABLE campaigns ADD COLUMN quotes text[] NOT NULL DEFAULT '{}';
UPDATE campaigns SET quotes = ARRAY(SELECT gap ->> 'quote' FROM jsonb_array_elements(unsupported) gap);
ALTER TABLE campaigns DROP COLUMN unsupported, DROP COLUMN gaps_accepted;
ALTER TABLE campaigns RENAME COLUMN quotes TO unsupported;
ALTER TABLE campaigns ALTER COLUMN unsupported DROP DEFAULT;
