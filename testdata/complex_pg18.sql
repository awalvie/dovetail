-- Loaded into a second database on PostgreSQL 18 and later only: it uses
-- features that older servers do not know.
--
-- A NOT ENFORCED foreign key: the server does not check it and does not
-- run its ON DELETE rule, so a delete impact must skip it.
CREATE TABLE warehouses (
    id   bigint PRIMARY KEY,
    name text   NOT NULL
);

CREATE TABLE stock_notes (
    id           bigint PRIMARY KEY,
    warehouse_id bigint,
    CONSTRAINT stock_notes_warehouse_fk FOREIGN KEY (warehouse_id)
        REFERENCES warehouses (id) ON DELETE CASCADE NOT ENFORCED
);

CREATE TABLE stock_counts (
    id           bigint PRIMARY KEY,
    warehouse_id bigint NOT NULL REFERENCES warehouses (id) ON DELETE CASCADE
);
