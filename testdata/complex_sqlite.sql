-- A made-up marketplace schema for testing dovetail (SQLite dialect).
--
-- Adapted from complex.sql. Table names are the same, with two changes:
-- SQLite has one schema, so billing.* and audit.* tables lose their prefix.
-- PostgreSQL-only features are gone: enums (now CHECK), partitions,
-- materialized views, schemas, identity columns (now AUTOINCREMENT).

PRAGMA foreign_keys = ON;

-- Identity and organisation ------------------------------------------------

CREATE TABLE users (
    id              integer      PRIMARY KEY AUTOINCREMENT,
    email           text        NOT NULL UNIQUE,
    display_name    text        NOT NULL,
    primary_team_id bigint REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED, -- cycle with teams
    invited_by_id   bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at      text NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at      text
);

CREATE TABLE user_profiles (
    user_id    bigint PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    bio        text,
    avatar_url text,
    locale     text   NOT NULL DEFAULT 'en'
);

CREATE TABLE teams (
    id      integer PRIMARY KEY AUTOINCREMENT,
    name    text   NOT NULL UNIQUE,
    lead_id bigint REFERENCES users (id) ON DELETE SET NULL
);

CREATE TABLE team_members (
    team_id   bigint      NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    user_id   bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    joined_at text NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (team_id, user_id)
);

CREATE TABLE roles (
    id   integer PRIMARY KEY AUTOINCREMENT,
    name text     NOT NULL UNIQUE
);

CREATE TABLE permissions (
    id   integer PRIMARY KEY AUTOINCREMENT,
    code text     NOT NULL UNIQUE
);

CREATE TABLE role_permissions (
    role_id       smallint NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id smallint NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE user_roles (
    user_id bigint   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id smallint NOT NULL REFERENCES roles (id),
    team_id bigint            REFERENCES teams (id), -- NULL means global role
    UNIQUE (user_id, role_id, team_id)
);

CREATE TABLE employees (
    id         integer PRIMARY KEY AUTOINCREMENT,
    user_id    bigint NOT NULL UNIQUE REFERENCES users (id),
    manager_id bigint REFERENCES employees (id),
    title      text   NOT NULL
);

CREATE TABLE api_keys (
    id           integer      PRIMARY KEY AUTOINCREMENT,
    user_id      bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   blob       NOT NULL UNIQUE,
    last_used_at text,
    expires_at   text NOT NULL,
    CHECK (last_used_at IS NULL OR last_used_at <= expires_at)
);

-- Catalogue ---------------------------------------------------------------

CREATE TABLE categories (
    id        integer PRIMARY KEY AUTOINCREMENT,
    parent_id integer REFERENCES categories (id) ON DELETE RESTRICT,
    slug      text    NOT NULL UNIQUE,
    name      text    NOT NULL
);

CREATE TABLE sellers (
    id          integer PRIMARY KEY AUTOINCREMENT,
    owner_id    bigint NOT NULL REFERENCES users (id),
    team_id     bigint REFERENCES teams (id),
    legal_name  text   NOT NULL,
    vat_number  text   UNIQUE,
    verified_at text
);

CREATE TABLE products (
    id                       integer        PRIMARY KEY AUTOINCREMENT,
    seller_id                bigint        NOT NULL REFERENCES sellers (id),
    category_id              integer       NOT NULL REFERENCES categories (id),
    sku                      text          NOT NULL,
    title                    text          NOT NULL,
    subtitle                 text,
    description_markdown     text,
    brand                    text,
    model_number             text,
    gtin                     text,
    price_cents              integer       NOT NULL CHECK (price_cents >= 0),
    compare_at_price_cents   integer,
    currency                 char(3)       NOT NULL DEFAULT 'EUR',
    tax_rate                 numeric(5, 4) NOT NULL DEFAULT 0.25,
    price_with_tax_cents     integer       GENERATED ALWAYS AS (cast(round(price_cents * (1 + tax_rate)) as integer)) STORED,
    weight_grams             integer,
    length_mm                integer,
    width_mm                 integer,
    height_mm                integer,
    stock_quantity           integer       NOT NULL DEFAULT 0,
    low_stock_threshold      integer       NOT NULL DEFAULT 5,
    is_digital               boolean       NOT NULL DEFAULT false,
    is_published             boolean       NOT NULL DEFAULT false,
    requires_age_verification boolean      NOT NULL DEFAULT false,
    search_vector            text,
    metadata                 text         NOT NULL DEFAULT '{}',
    created_by_id            bigint        REFERENCES users (id),
    updated_by_id            bigint        REFERENCES users (id),
    created_at               text   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at               text   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (seller_id, sku)
);

CREATE INDEX products_search_idx ON products (search_vector);
CREATE INDEX products_published_idx ON products (category_id) WHERE is_published;

CREATE TABLE product_variants (
    id          integer  PRIMARY KEY AUTOINCREMENT,
    product_id  bigint  NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    option_name text    NOT NULL,
    price_cents integer
);

CREATE TABLE tags (
    id   integer PRIMARY KEY AUTOINCREMENT,
    name text    NOT NULL UNIQUE
);

CREATE TABLE product_tags (
    product_id bigint  NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    tag_id     integer NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (product_id, tag_id)
);

CREATE TABLE reviews (
    id         integer   PRIMARY KEY AUTOINCREMENT,
    product_id bigint   NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    author_id  bigint   NOT NULL REFERENCES users (id),
    rating     smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    body       text,
    UNIQUE (product_id, author_id)
);

CREATE TABLE comments (
    id        integer PRIMARY KEY AUTOINCREMENT,
    review_id bigint NOT NULL REFERENCES reviews (id) ON DELETE CASCADE,
    parent_id bigint REFERENCES comments (id) ON DELETE CASCADE,
    author_id bigint NOT NULL REFERENCES users (id),
    body      text   NOT NULL
);

-- Ordering ----------------------------------------------------------------

CREATE TABLE addresses (
    id          integer PRIMARY KEY AUTOINCREMENT,
    user_id     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    line1       text   NOT NULL,
    line2       text,
    postal_code text   NOT NULL,
    city        text   NOT NULL,
    country     char(2) NOT NULL
);

CREATE TABLE carts (
    id         integer      PRIMARY KEY AUTOINCREMENT,
    user_id    bigint      REFERENCES users (id) ON DELETE CASCADE, -- NULL for guest carts
    session_id text        NOT NULL UNIQUE,
    created_at text NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE cart_items (
    cart_id    bigint  NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    variant_id bigint  NOT NULL REFERENCES product_variants (id),
    quantity   integer NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (cart_id, variant_id)
);

CREATE TABLE orders (
    id                  integer       PRIMARY KEY AUTOINCREMENT,
    buyer_id            bigint       NOT NULL REFERENCES users (id),
    cart_id             bigint       UNIQUE REFERENCES carts (id),
    billing_address_id  bigint       NOT NULL REFERENCES addresses (id),
    shipping_address_id bigint       REFERENCES addresses (id), -- NULL for digital orders
    status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'placed', 'paid', 'shipped', 'delivered', 'cancelled')),
    placed_at           text
);

CREATE TABLE order_items (
    order_id    bigint  NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    line_no     smallint NOT NULL,
    variant_id  bigint  NOT NULL REFERENCES product_variants (id),
    quantity    integer NOT NULL CHECK (quantity > 0),
    price_cents integer NOT NULL,
    PRIMARY KEY (order_id, line_no)
);

CREATE TABLE shipments (
    id           integer PRIMARY KEY AUTOINCREMENT,
    order_id     bigint NOT NULL REFERENCES orders (id),
    carrier      text   NOT NULL,
    tracking_ref text,
    shipped_at   text
);

CREATE TABLE shipment_items (
    shipment_id bigint   NOT NULL REFERENCES shipments (id) ON DELETE CASCADE,
    order_id    bigint   NOT NULL,
    line_no     smallint NOT NULL,
    quantity    integer  NOT NULL,
    PRIMARY KEY (shipment_id, order_id, line_no),
    FOREIGN KEY (order_id, line_no) REFERENCES order_items (order_id, line_no)
);

CREATE TABLE messages (
    id           integer PRIMARY KEY AUTOINCREMENT,
    sender_id    bigint NOT NULL REFERENCES users (id),
    recipient_id bigint NOT NULL REFERENCES users (id),
    order_id     bigint REFERENCES orders (id),
    body         text   NOT NULL,
    CHECK (sender_id <> recipient_id)
);

-- No foreign key: target_type + target_id point at any table.
CREATE TABLE attachments (
    id          integer PRIMARY KEY AUTOINCREMENT,
    target_type text   NOT NULL CHECK (target_type IN ('product', 'review', 'message')),
    target_id   bigint NOT NULL,
    uploader_id bigint NOT NULL REFERENCES users (id),
    file_key    text   NOT NULL
);

-- Billing (second schema) -------------------------------------------------

CREATE TABLE invoices (
    id          integer                 PRIMARY KEY AUTOINCREMENT,
    order_id    bigint                 NOT NULL UNIQUE REFERENCES orders (id),
    seller_id   bigint                 NOT NULL REFERENCES sellers (id),
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'paid', 'void', 'uncollectible')),
    total_cents integer                NOT NULL,
    issued_at   text            NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE payments (
    id           integer      PRIMARY KEY AUTOINCREMENT,
    invoice_id   bigint      NOT NULL REFERENCES invoices (id),
    provider     text        NOT NULL,
    provider_ref text        NOT NULL,
    amount_cents integer     NOT NULL,
    captured_at  text,
    UNIQUE (provider, provider_ref)
);

CREATE TABLE refunds (
    id           integer  PRIMARY KEY AUTOINCREMENT,
    payment_id   bigint  NOT NULL REFERENCES payments (id),
    approved_by  bigint  REFERENCES employees (id),
    amount_cents integer NOT NULL CHECK (amount_cents > 0),
    reason       text
);

CREATE TABLE payouts (
    id           integer  PRIMARY KEY AUTOINCREMENT,
    seller_id    bigint  NOT NULL REFERENCES sellers (id),
    amount_cents integer NOT NULL,
    period       text NOT NULL
);

CREATE TABLE "LegacyImport" (
    "RowId"        integer PRIMARY KEY,
    "Customer Ref" text,
    "InvoiceNo"    text
);

-- Audit (partitioned) -----------------------------------------------------

CREATE TABLE events (
    id          integer,
    actor_id    bigint      REFERENCES users (id),
    action      text        NOT NULL,
    entity_type text        NOT NULL,
    entity_id   bigint      NOT NULL,
    payload     text,
    occurred_at text NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id, occurred_at)
);


-- Isolated tables ---------------------------------------------------------

CREATE TABLE schema_migrations (
    version    bigint      PRIMARY KEY,
    applied_at text NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE feature_flags (
    key        text    PRIMARY KEY,
    enabled    boolean NOT NULL DEFAULT false,
    rules      text
);

-- Views -------------------------------------------------------------------

CREATE VIEW seller_revenue AS
SELECT s.id AS seller_id, s.legal_name, sum(i.total_cents) AS revenue_cents
FROM sellers s
JOIN invoices i ON i.seller_id = s.id
WHERE i.status = 'paid'
GROUP BY s.id, s.legal_name;


-- Row estimates: only users has statistics. Other tables are unknown.
INSERT INTO users (email, display_name) VALUES
    ('a@example.com', 'A'), ('b@example.com', 'B'), ('c@example.com', 'C');
ANALYZE users;
