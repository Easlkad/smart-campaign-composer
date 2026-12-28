-- +goose Up
-- Prices are whole kuruş, so sums never pick up rounding errors.
CREATE TABLE products (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    name         text   NOT NULL UNIQUE,
    category     text   NOT NULL,
    price_kurus  bigint NOT NULL CHECK (price_kurus > 0)
);

CREATE TABLE carts (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    customer_id  uuid        NOT NULL REFERENCES customers (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX carts_customer_id_idx ON carts (customer_id);

CREATE TABLE cart_items (
    cart_id     uuid        NOT NULL REFERENCES carts (id),
    product_id  uuid        NOT NULL REFERENCES products (id),
    quantity    integer     NOT NULL CHECK (quantity > 0),
    added_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (cart_id, product_id)
);

CREATE TABLE orders (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    customer_id  uuid        NOT NULL REFERENCES customers (id),
    ordered_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX orders_customer_id_ordered_at_idx ON orders (customer_id, ordered_at);

CREATE TABLE order_items (
    order_id          uuid    NOT NULL REFERENCES orders (id),
    product_id        uuid    NOT NULL REFERENCES products (id),
    quantity          integer NOT NULL CHECK (quantity > 0),
    -- Copied from the product, because its price can change after the order.
    unit_price_kurus  bigint  NOT NULL CHECK (unit_price_kurus > 0),
    PRIMARY KEY (order_id, product_id)
);

-- +goose Down
DROP TABLE order_items, orders, cart_items, carts, products;
