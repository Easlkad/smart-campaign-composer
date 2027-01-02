-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    username      text NOT NULL UNIQUE CHECK (username = lower(username)),
    name          text NOT NULL,
    role          text NOT NULL CHECK (role IN ('marketer', 'approver')),
    password_hash text NOT NULL,
    -- Users are never deleted, because campaigns point to them.
    disabled_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Only the hash of a token is kept: who reads the database cannot sign in with it.
CREATE TABLE sessions (
    token_hash   bytea PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users (id),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL
);

-- The name is hashed, because people sometimes type their password there.
CREATE TABLE sign_in_attempts (
    username_hash bytea PRIMARY KEY,
    attempts      int NOT NULL,
    started_at    timestamptz NOT NULL
);

-- NULL means that it happened before there were users.
ALTER TABLE campaigns
    ADD COLUMN IF NOT EXISTS created_by  uuid REFERENCES users (id),
    ADD COLUMN IF NOT EXISTS approved_by uuid REFERENCES users (id),
    ADD COLUMN IF NOT EXISTS stopped_by  uuid REFERENCES users (id);

-- +goose Down
-- The users and the columns of campaigns stay on purpose: an older version works
-- beside them, and nobody could find out again who has approved a campaign.
DROP TABLE sign_in_attempts;
DROP TABLE sessions;
