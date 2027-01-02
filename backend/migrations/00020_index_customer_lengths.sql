-- +goose NO TRANSACTION
-- CONCURRENTLY lets customers be written while the indexes are built, and does
-- not work inside a transaction. When a build is interrupted, it leaves an
-- index that is never used. So every index is dropped first, and running the
-- migration again repairs it.

-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS customers_sample_idx;
CREATE INDEX CONCURRENTLY customers_sample_idx ON customers
    ((char_length(first_name) + char_length(last_name) + char_length(city)) DESC, id) WHERE deleted_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS customers_city_idx;
CREATE INDEX CONCURRENTLY customers_city_idx ON customers (city) WHERE deleted_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS customers_first_name_length_idx;
CREATE INDEX CONCURRENTLY customers_first_name_length_idx ON customers (char_length(first_name) DESC) WHERE deleted_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS customers_last_name_length_idx;
CREATE INDEX CONCURRENTLY customers_last_name_length_idx ON customers (char_length(last_name) DESC) WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS customers_last_name_length_idx;
DROP INDEX CONCURRENTLY IF EXISTS customers_first_name_length_idx;
DROP INDEX CONCURRENTLY IF EXISTS customers_city_idx;
DROP INDEX CONCURRENTLY IF EXISTS customers_sample_idx;
