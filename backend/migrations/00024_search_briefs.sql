-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- The four forms of the letter "i" become one. Briefs mix Turkish with other
-- languages, and "Instagram" would be "ınstagram" by the Turkish rule.
-- Pasted text may keep the mark of a letter as a character of its own. Only such
-- text is normalized, because normalizing every brief doubles the time below.
CREATE FUNCTION fold_letters(original text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    RETURN lower(translate(
        CASE WHEN original ~ '[\u0300-\u036f]' THEN normalize(original, NFC) ELSE original END,
        'İIı', 'iii') COLLATE pg_c_utf8);

-- Stored, because folding every brief again makes a search several times slower.
-- The table is locked while it is rewritten: 4 seconds for 300,000 campaigns.
ALTER TABLE campaigns ADD COLUMN brief_folded text GENERATED ALWAYS AS (fold_letters(brief)) STORED;

-- +goose Down
-- The extension stays: somebody else may use it by now.
ALTER TABLE campaigns DROP COLUMN brief_folded;
DROP FUNCTION fold_letters;
