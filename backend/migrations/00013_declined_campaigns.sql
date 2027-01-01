-- +goose Up
-- Why the model has refused to write a text for this campaign, empty if it
-- never did. Going down keeps both, so they may be here already.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS declined text NOT NULL DEFAULT '';
-- Also holds against an older version of the application, which does not know
-- the column.
ALTER TABLE campaigns DROP CONSTRAINT IF EXISTS campaigns_declined_never_approved;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_declined_never_approved CHECK (declined = '' OR approved_at IS NULL);

-- +goose Down
-- Nothing is undone on purpose. Without the column the older version would let
-- these drafts be approved, and their reason would be lost.
SELECT 1;
