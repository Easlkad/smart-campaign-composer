-- +goose NO TRANSACTION
-- Like 00024, this does not stop anybody from saving campaigns, and running it
-- again goes on where it was interrupted.

-- +goose Up
SET lock_timeout = '1s';

-- What happened to a campaign. Whoever writes here has locked the campaign, so
-- the numbers have no gaps and follow the order of the changes.
CREATE TABLE IF NOT EXISTS campaign_events (
    campaign_id uuid        NOT NULL REFERENCES campaigns (id),
    number      integer     NOT NULL,
    -- The first of the edits that one person made in a row, or the event itself.
    group_start integer     NOT NULL,
    -- The version that the event belongs to or has made.
    version     integer     NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('created', 'edited', 'restored', 'approval_requested', 'request_ended',
        'approved', 'scheduled', 'cancelled', 'stopped', 'declined', 'tracking_started')),
    -- Not now(), which is from before the wait for the campaign.
    at          timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_id    uuid        REFERENCES users (id),
    details     jsonb       NOT NULL DEFAULT '{}',
    -- The whole draft, for events that made a version.
    draft       jsonb,
    PRIMARY KEY (campaign_id, number),
    CHECK (group_start BETWEEN 1 AND number),
    CHECK (draft IS NOT NULL OR kind NOT IN ('edited', 'restored', 'tracking_started'))
);
CREATE UNIQUE INDEX IF NOT EXISTS campaign_events_version_idx ON campaign_events (campaign_id, version) WHERE draft IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION keep_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'the history of campaigns cannot be changed';
END $$;
-- +goose StatementEnd
CREATE OR REPLACE TRIGGER campaign_events_keep BEFORE UPDATE OR DELETE ON campaign_events
    FOR EACH ROW EXECUTE FUNCTION keep_history();
CREATE OR REPLACE TRIGGER campaign_events_keep_all BEFORE TRUNCATE ON campaign_events
    FOR EACH STATEMENT EXECUTE FUNCTION keep_history();

-- What is known about older campaigns. Their earlier drafts are lost, so the
-- draft of now is the first one that is kept.
-- +goose StatementBegin
DO $$
DECLARE
    part uuid[];
    place uuid := '00000000-0000-0000-0000-000000000000';
BEGIN
    LOOP
        SELECT array_agg(id ORDER BY id) INTO part FROM (SELECT id FROM campaigns WHERE id > place ORDER BY id LIMIT 1000) next;
        EXIT WHEN part IS NULL;
        INSERT INTO campaign_events (campaign_id, number, group_start, version, kind, at, actor_id, details, draft)
        SELECT id, number, number, version, kind, at, actor_id, details, draft FROM (
            SELECT c.id, e.*, row_number() OVER (PARTITION BY c.id ORDER BY e.place) AS number
            FROM campaigns c
            CROSS JOIN LATERAL (
                SELECT jsonb_build_object('rule', c.rule, 'angle_b', c.angle_b, 'unsupported', c.unsupported, 'texts', coalesce(
                    jsonb_agg(to_jsonb(text) - 'campaign_id' ORDER BY text.language <> c.language, text.language, text.variant), '[]')) AS draft
                FROM campaign_contents text WHERE text.campaign_id = c.id
            ) now
            CROSS JOIN LATERAL (VALUES
                (1, 'created', 1, c.created_at, c.created_by, '{}'::jsonb, CASE WHEN c.version = 1 THEN now.draft END),
                (2, 'approval_requested', c.approval_requested_version, c.approval_requested_at, c.approval_requested_by, '{}', NULL),
                (3, 'approved', c.version, c.approved_at, c.approved_by,
                    jsonb_build_object('gaps_accepted', c.gaps_accepted, 'fallbacks_accepted', c.fallbacks_accepted), NULL),
                (4, 'scheduled', c.version, CASE WHEN c.scheduled_at IS NOT NULL THEN c.approved_at END, c.approved_by,
                    jsonb_build_object('scheduled_at', c.scheduled_at), NULL),
                (5, CASE WHEN c.scheduled_at > c.stopped_at THEN 'cancelled' ELSE 'stopped' END, c.version, c.stopped_at, c.stopped_by, '{}', NULL),
                (6, 'tracking_started', c.version, CASE WHEN c.version > 1 THEN clock_timestamp() END, NULL, '{}', now.draft)
            ) e (place, kind, version, at, actor_id, details, draft)
            WHERE c.id = ANY(part) AND e.at IS NOT NULL
                AND NOT EXISTS (SELECT FROM campaign_events known WHERE known.campaign_id = c.id)
        ) past;
        COMMIT;
        place := part[cardinality(part)];
    END LOOP;
END $$;
-- +goose StatementEnd
RESET lock_timeout;

-- +goose Down
SET lock_timeout = '1s';
DROP TABLE IF EXISTS campaign_events;
DROP FUNCTION IF EXISTS keep_history;
RESET lock_timeout;
