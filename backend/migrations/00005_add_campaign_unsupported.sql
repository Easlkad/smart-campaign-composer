-- +goose Up
-- The parts of the brief that the rule could not express. Whoever approves
-- the campaign must see them, also after the page has been reloaded.
ALTER TABLE campaigns ADD COLUMN unsupported text[] NOT NULL DEFAULT '{}';
ALTER TABLE campaigns ALTER COLUMN unsupported DROP DEFAULT;

-- +goose Down
ALTER TABLE campaigns DROP COLUMN unsupported;
