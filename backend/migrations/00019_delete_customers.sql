-- +goose Up
-- The row of a deleted customer stays, so that messages, orders and statistics
-- keep what they refer to. Everything personal is removed from it. The email and
-- the phone become free for somebody who registers again.
ALTER TABLE customers ADD COLUMN deleted_at timestamptz;
-- After a rollback the customers are still recognized, only the date is lost.
UPDATE customers SET deleted_at = now() WHERE email = 'deleted:' || id;
ALTER TABLE customers ADD CONSTRAINT customers_deleted_without_personal_data CHECK (
    deleted_at IS NULL
    OR (first_name = '' AND last_name = '' AND city = '' AND language IS NULL
        AND email = 'deleted:' || id AND phone = 'deleted:' || id)
);

-- +goose Down
-- Their consents were withdrawn, so the older version sends them nothing.
ALTER TABLE customers
    DROP CONSTRAINT customers_deleted_without_personal_data,
    DROP COLUMN deleted_at;
