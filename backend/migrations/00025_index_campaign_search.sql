-- +goose NO TRANSACTION
-- See 00020 for CONCURRENTLY, and for why every index is dropped first.

-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS campaigns_brief_idx;
CREATE INDEX CONCURRENTLY campaigns_brief_idx ON campaigns USING gin (brief_folded gin_trgm_ops);
DROP INDEX CONCURRENTLY IF EXISTS campaigns_creator_idx;
CREATE INDEX CONCURRENTLY campaigns_creator_idx ON campaigns (created_by, id);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS campaigns_creator_idx;
DROP INDEX CONCURRENTLY IF EXISTS campaigns_brief_idx;
