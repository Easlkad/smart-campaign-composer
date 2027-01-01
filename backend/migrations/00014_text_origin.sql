-- +goose Up
-- The rule that a text was written for, or that the marketer has checked it
-- against. NULL means the rule of the campaign, as for everything written before.
ALTER TABLE campaign_contents ADD COLUMN IF NOT EXISTS written_for jsonb;
-- Nobody knows it for the texts of before. True keeps them from being replaced.
ALTER TABLE campaign_contents ADD COLUMN IF NOT EXISTS edited boolean NOT NULL DEFAULT true;

-- +goose Down
-- The columns stay on purpose: an older version works beside them, and without
-- them a text for another audience would look right after the next upgrade.
SELECT 1;
