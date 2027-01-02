-- +goose NO TRANSACTION
-- Campaigns can be read and saved while this runs. One transaction would keep
-- the table locked until every brief is folded. Every step can be repeated, so
-- running the migration again goes on where it was interrupted.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- The four forms of the letter "i" become one. Briefs mix Turkish with other
-- languages, and "Instagram" would be "ınstagram" by the Turkish rule.
-- Pasted text may keep the mark of a letter as a character of its own. Only such
-- text is normalized, because normalizing every brief doubles the time.
CREATE OR REPLACE FUNCTION fold_letters(original text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    RETURN lower(translate(
        CASE WHEN original ~ '[\u0300-\u036f]' THEN normalize(original, NFC) ELSE original END,
        'İIı', 'iii') COLLATE pg_c_utf8);

-- Whoever waits for a lock on the table makes everybody else wait behind them.
SET lock_timeout = '1s';

-- Stored, because folding every brief again makes a search several times slower.
-- A generated column would do the same, but adding one rewrites the locked table.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS brief_folded text;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fold_brief() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.brief_folded := fold_letters(NEW.brief);
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- Writing the folded brief itself fires it too, so it cannot be set to anything else.
CREATE OR REPLACE TRIGGER campaigns_fold_brief BEFORE INSERT OR UPDATE OF brief, brief_folded ON campaigns
    FOR EACH ROW EXECUTE FUNCTION fold_brief();

-- From here on every save folds its brief. This does the same for the others, a
-- thousand at a time. A campaign that somebody is changing is left for later:
-- waiting for it would block the rest of its thousand.
-- +goose StatementBegin
DO $$
DECLARE
    part uuid[];
    place uuid;
    passes int := 0;
BEGIN
    WHILE EXISTS (SELECT FROM campaigns WHERE brief_folded IS NULL) LOOP
        IF passes > 0 THEN
            PERFORM pg_sleep(0.2);
        END IF;
        IF passes > 300 THEN
            RAISE EXCEPTION 'some campaigns have been locked for a minute, run the migration again';
        END IF;
        place := '00000000-0000-0000-0000-000000000000';
        LOOP
            SELECT array_agg(id ORDER BY id) INTO part FROM (
                SELECT id FROM campaigns WHERE id > place AND brief_folded IS NULL
                ORDER BY id LIMIT 1000 FOR NO KEY UPDATE SKIP LOCKED
            ) unfolded;
            EXIT WHEN part IS NULL;
            UPDATE campaigns SET brief_folded = '' WHERE id = ANY(part);
            COMMIT;
            place := part[cardinality(part)];
        END LOOP;
        passes := passes + 1;
    END LOOP;
END $$;
-- +goose StatementEnd

-- NOT VALID needs the lock only for a moment. Validating reads the whole table,
-- and lets everybody write meanwhile.
ALTER TABLE campaigns DROP CONSTRAINT IF EXISTS campaigns_brief_folded_not_null;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_brief_folded_not_null NOT NULL brief_folded NOT VALID;
ALTER TABLE campaigns VALIDATE CONSTRAINT campaigns_brief_folded_not_null;
RESET lock_timeout;

-- +goose Down
-- The extension stays: somebody else may use it by now.
SET lock_timeout = '1s';
DROP TRIGGER IF EXISTS campaigns_fold_brief ON campaigns;
DROP FUNCTION IF EXISTS fold_brief;
ALTER TABLE campaigns DROP COLUMN IF EXISTS brief_folded;
DROP FUNCTION IF EXISTS fold_letters;
RESET lock_timeout;
