-- +goose Up
-- Text A was written again after the marketer had edited this text B, which
-- may now say the same.
ALTER TABLE campaign_contents ADD COLUMN IF NOT EXISTS recheck boolean NOT NULL DEFAULT false;

-- +goose Down
-- The column stays for the same reason as the ones of 00014.
SELECT 1;
