-- +goose Up
-- A request is for one version of the campaign: every edit makes a new version,
-- which nobody has asked to approve. So no edit can forget to end the request.
ALTER TABLE campaigns
    ADD COLUMN IF NOT EXISTS approval_requested_at      timestamptz,
    ADD COLUMN IF NOT EXISTS approval_requested_by      uuid REFERENCES users (id),
    ADD COLUMN IF NOT EXISTS approval_requested_version int;
CREATE INDEX campaigns_awaiting_approval_idx ON campaigns (approval_requested_at)
    WHERE approval_requested_version = version AND approved_at IS NULL AND declined = '';

-- +goose Down
-- The columns stay on purpose, like the people in the migration before.
DROP INDEX campaigns_awaiting_approval_idx;
