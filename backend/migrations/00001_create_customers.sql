-- +goose Up
CREATE TABLE customers (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    first_name  text        NOT NULL,
    last_name   text        NOT NULL,
    email       text        NOT NULL UNIQUE,
    phone       text        NOT NULL UNIQUE,
    city        text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE customers;
