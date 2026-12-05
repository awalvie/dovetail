-- A made-up marketplace schema for testing dovetail views (PostgreSQL 16+).
--
-- Hard cases it covers:
--   hub table ............ users (referenced by 15+ tables)
--   self references ...... categories, employees, comments
--   many-to-many ......... product_tags, team_members, role_permissions
--   one-to-one ........... user_profiles (unique FK)
--   composite keys ....... order_items PK, shipment_items -> order_items FK
--   two FKs, same pair ... orders -> addresses, messages -> users
--   FK cycle ............. users <-> teams
--   cross-schema FKs ..... billing.*, audit.* -> public.*
--   long FK chain ........ refunds -> payments -> invoices -> orders -> carts -> users
--   no FK (implicit) ..... attachments (target_type, target_id)
--   isolated tables ...... schema_migrations, feature_flags
--   wide table ........... products (30 columns)
--   other objects ........ enums, views, check constraints, partitioned table,
--                          generated column, quoted mixed-case names

CREATE SCHEMA billing;
CREATE SCHEMA audit;

CREATE TYPE order_status AS ENUM ('draft', 'placed', 'paid', 'shipped', 'delivered', 'cancelled');
CREATE TYPE billing.invoice_status AS ENUM ('open', 'paid', 'void', 'uncollectible');

-- Identity and organisation ------------------------------------------------

CREATE TABLE users (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email           text        NOT NULL UNIQUE,
    display_name    text        NOT NULL,
    primary_team_id bigint,     -- FK added after teams (cycle)
    invited_by_id   bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    deleted_at      timestamptz
);

CREATE TABLE user_profiles (
    user_id    bigint PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    bio        text,
    avatar_url text,
    locale     text   NOT NULL DEFAULT 'en'
);

CREATE TABLE teams (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name    text   NOT NULL UNIQUE,
    lead_id bigint REFERENCES users (id) ON DELETE SET NULL
);

ALTER TABLE users
    ADD CONSTRAINT users_primary_team_fk
    FOREIGN KEY (primary_team_id) REFERENCES teams (id)
    DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE team_members (
    team_id   bigint      NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    user_id   bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    joined_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id)
);

CREATE TABLE roles (
    id   smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text     NOT NULL UNIQUE
);

CREATE TABLE permissions (
    id   smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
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
    UNIQUE NULLS NOT DISTINCT (user_id, role_id, team_id)
);

CREATE TABLE employees (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL UNIQUE REFERENCES users (id),
    manager_id bigint REFERENCES employees (id),
    title      text   NOT NULL
);

CREATE TABLE api_keys (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   bytea       NOT NULL UNIQUE,
    last_used_at timestamptz,
    expires_at   timestamptz NOT NULL,
    CHECK (last_used_at IS NULL OR last_used_at <= expires_at)
);

-- Catalogue ---------------------------------------------------------------

CREATE TABLE categories (
    id        integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id integer REFERENCES categories (id) ON DELETE RESTRICT,
    slug      text    NOT NULL UNIQUE,
    name      text    NOT NULL
);

CREATE TABLE sellers (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id    bigint NOT NULL REFERENCES users (id),
    team_id     bigint REFERENCES teams (id),
    legal_name  text   NOT NULL,
    vat_number  text   UNIQUE,
    verified_at timestamptz
);

CREATE TABLE products (
    id                       bigint        GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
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
    price_with_tax_cents     integer       GENERATED ALWAYS AS (round(price_cents * (1 + tax_rate))::integer) STORED,
    weight_grams             integer,
    length_mm                integer,
    width_mm                 integer,
    height_mm                integer,
    stock_quantity           integer       NOT NULL DEFAULT 0,
    low_stock_threshold      integer       NOT NULL DEFAULT 5,
    is_digital               boolean       NOT NULL DEFAULT false,
    is_published             boolean       NOT NULL DEFAULT false,
    requires_age_verification boolean      NOT NULL DEFAULT false,
    search_vector            tsvector,
    metadata                 jsonb         NOT NULL DEFAULT '{}',
    created_by_id            bigint        REFERENCES users (id),
    updated_by_id            bigint        REFERENCES users (id),
    created_at               timestamptz   NOT NULL DEFAULT now(),
    updated_at               timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (seller_id, sku)
);

CREATE INDEX products_search_idx ON products USING gin (search_vector);
CREATE INDEX products_published_idx ON products (category_id) WHERE is_published;

CREATE TABLE product_variants (
    id          bigint  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id  bigint  NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    option_name text    NOT NULL,
    price_cents integer
);

CREATE TABLE tags (
    id   integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text    NOT NULL UNIQUE
);

CREATE TABLE product_tags (
    product_id bigint  NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    tag_id     integer NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (product_id, tag_id)
);

CREATE TABLE reviews (
    id         bigint   GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint   NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    author_id  bigint   NOT NULL REFERENCES users (id),
    rating     smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    body       text,
    UNIQUE (product_id, author_id)
);

CREATE TABLE comments (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    review_id bigint NOT NULL REFERENCES reviews (id) ON DELETE CASCADE,
    parent_id bigint REFERENCES comments (id) ON DELETE CASCADE,
    author_id bigint NOT NULL REFERENCES users (id),
    body      text   NOT NULL
);

-- Ordering ----------------------------------------------------------------

CREATE TABLE addresses (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    line1       text   NOT NULL,
    line2       text,
    postal_code text   NOT NULL,
    city        text   NOT NULL,
    country     char(2) NOT NULL
);

CREATE TABLE carts (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint      REFERENCES users (id) ON DELETE CASCADE, -- NULL for guest carts
    session_id uuid        NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE cart_items (
    cart_id    bigint  NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    variant_id bigint  NOT NULL REFERENCES product_variants (id),
    quantity   integer NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (cart_id, variant_id)
);

CREATE TABLE orders (
    id                  bigint       GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    buyer_id            bigint       NOT NULL REFERENCES users (id),
    cart_id             bigint       UNIQUE REFERENCES carts (id),
    billing_address_id  bigint       NOT NULL REFERENCES addresses (id),
    shipping_address_id bigint       REFERENCES addresses (id), -- NULL for digital orders
    status              order_status NOT NULL DEFAULT 'draft',
    placed_at           timestamptz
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
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id     bigint NOT NULL REFERENCES orders (id),
    carrier      text   NOT NULL,
    tracking_ref text,
    shipped_at   timestamptz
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
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sender_id    bigint NOT NULL REFERENCES users (id),
    recipient_id bigint NOT NULL REFERENCES users (id),
    order_id     bigint REFERENCES orders (id),
    body         text   NOT NULL,
    CHECK (sender_id <> recipient_id)
);

-- No foreign key: target_type + target_id point at any table.
CREATE TABLE attachments (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    target_type text   NOT NULL CHECK (target_type IN ('product', 'review', 'message')),
    target_id   bigint NOT NULL,
    uploader_id bigint NOT NULL REFERENCES users (id),
    file_key    text   NOT NULL
);

-- Billing (second schema) -------------------------------------------------

CREATE TABLE billing.invoices (
    id          bigint                 GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    bigint                 NOT NULL UNIQUE REFERENCES public.orders (id),
    seller_id   bigint                 NOT NULL REFERENCES public.sellers (id),
    status      billing.invoice_status NOT NULL DEFAULT 'open',
    total_cents integer                NOT NULL,
    issued_at   timestamptz            NOT NULL DEFAULT now()
);

CREATE TABLE billing.payments (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    invoice_id   bigint      NOT NULL REFERENCES billing.invoices (id),
    provider     text        NOT NULL,
    provider_ref text        NOT NULL,
    amount_cents integer     NOT NULL,
    captured_at  timestamptz,
    UNIQUE (provider, provider_ref)
);

CREATE TABLE billing.refunds (
    id           bigint  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    payment_id   bigint  NOT NULL REFERENCES billing.payments (id),
    approved_by  bigint  REFERENCES public.employees (id),
    amount_cents integer NOT NULL CHECK (amount_cents > 0),
    reason       text
);

CREATE TABLE billing.payouts (
    id           bigint  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    seller_id    bigint  NOT NULL REFERENCES public.sellers (id),
    amount_cents integer NOT NULL,
    period       daterange NOT NULL
);

CREATE TABLE billing."LegacyImport" (
    "RowId"        integer PRIMARY KEY,
    "Customer Ref" text,
    "InvoiceNo"    text
);

-- Audit (partitioned) -----------------------------------------------------

CREATE TABLE audit.events (
    id          bigint      GENERATED ALWAYS AS IDENTITY,
    actor_id    bigint      REFERENCES public.users (id),
    action      text        NOT NULL,
    entity_type text        NOT NULL,
    entity_id   bigint      NOT NULL,
    payload     jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE TABLE audit.events_2026 PARTITION OF audit.events
    FOR VALUES FROM ('2026-01-01') TO ('2027-01-01');

-- Isolated tables ---------------------------------------------------------

CREATE TABLE schema_migrations (
    version    bigint      PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE feature_flags (
    key        text    PRIMARY KEY,
    enabled    boolean NOT NULL DEFAULT false,
    rules      jsonb
);

-- Views -------------------------------------------------------------------

CREATE VIEW seller_revenue AS
SELECT s.id AS seller_id, s.legal_name, sum(i.total_cents) AS revenue_cents
FROM sellers s
JOIN billing.invoices i ON i.seller_id = s.id
WHERE i.status = 'paid'
GROUP BY s.id, s.legal_name;

CREATE MATERIALIZED VIEW product_ratings AS
SELECT product_id, avg(rating)::numeric(3, 2) AS avg_rating, count(*) AS review_count
FROM reviews
GROUP BY product_id;

-- Catalog edge cases ------------------------------------------------------
--   SET DEFAULT, column-list SET NULL (PG 15+), NO ACTION vs RESTRICT,
--   legacy INHERITS, FK to a partitioned table, same name in two schemas,
--   delete trigger, NOT VALID FK, partial unique index.

CREATE TABLE ticket_queues (
    id   bigint PRIMARY KEY,
    name text   NOT NULL
);

CREATE TABLE teams_archive (
    id bigint PRIMARY KEY
);

CREATE TABLE tickets (
    id          bigint      PRIMARY KEY,
    queue_id    bigint      NOT NULL DEFAULT 1 REFERENCES ticket_queues (id) ON DELETE SET DEFAULT,
    assignee_id bigint      REFERENCES users (id) ON DELETE NO ACTION,
    reporter_id bigint      REFERENCES users (id) ON DELETE RESTRICT,
    team_id     bigint,
    ref         text        NOT NULL,
    closed_at   timestamptz
);

ALTER TABLE tickets
    ADD CONSTRAINT tickets_team_fk FOREIGN KEY (team_id) REFERENCES teams_archive (id) NOT VALID;

-- Partial: it does not make assignee_id one-to-one.
CREATE UNIQUE INDEX tickets_open_assignee_idx ON tickets (assignee_id) WHERE closed_at IS NULL;

CREATE FUNCTION tickets_log_delete() RETURNS trigger LANGUAGE plpgsql AS
$$ BEGIN RETURN OLD; END $$;

CREATE TRIGGER tickets_delete_log AFTER DELETE ON tickets
    FOR EACH ROW EXECUTE FUNCTION tickets_log_delete();

CREATE TABLE tenants (
    id bigint PRIMARY KEY
);

CREATE TABLE tenant_tickets (
    tenant_id bigint NOT NULL REFERENCES tenants (id),
    id        bigint NOT NULL,
    PRIMARY KEY (tenant_id, id)
);

CREATE TABLE tenant_replies (
    id        bigint PRIMARY KEY,
    tenant_id bigint NOT NULL,
    ticket_id bigint,
    FOREIGN KEY (tenant_id, ticket_id) REFERENCES tenant_tickets (tenant_id, id)
        ON DELETE SET NULL (ticket_id)
);

CREATE TABLE vehicles (
    id    bigint,
    plate text
);

CREATE TABLE cars (
    doors smallint
) INHERITS (vehicles);

CREATE TABLE audit.event_notes (
    id          bigint      PRIMARY KEY,
    event_id    bigint      NOT NULL,
    occurred_at timestamptz NOT NULL,
    note        text,
    FOREIGN KEY (event_id, occurred_at) REFERENCES audit.events (id, occurred_at)
);

CREATE TABLE settings (
    key   text PRIMARY KEY,
    value text
);

CREATE TABLE billing.settings (
    key      text    PRIMARY KEY,
    currency char(3) NOT NULL
);

-- Statistics: users has a known estimate; the partitioned table sums
-- its partitions.
INSERT INTO users (email, display_name) VALUES
    ('a@example.com', 'A'), ('b@example.com', 'B'), ('c@example.com', 'C');
INSERT INTO audit.events (action, entity_type, entity_id)
    SELECT 'x', 'user', g FROM generate_series(1, 5) AS g;
ANALYZE users;
ANALYZE audit.events_2026;
