-- Edge cases for relations in SQLite. Foreign keys are off so that
-- broken keys can exist.

CREATE TABLE parent (
    id    integer PRIMARY KEY,
    code  text,
    email text,
    tag   text
);
CREATE UNIQUE INDEX parent_code ON parent (code);
CREATE INDEX parent_tag ON parent (tag);

-- FK to a parent that does not exist.
CREATE TABLE ghost_child (
    id        integer PRIMARY KEY,
    ghost_id  integer REFERENCES ghost (id)
);

-- FK to columns that are not unique.
CREATE TABLE loose_child (
    id  integer PRIMARY KEY,
    tag text REFERENCES parent (tag)
);

-- NULL "to": resolves to the parent primary key.
CREATE TABLE implicit_child (
    id        integer PRIMARY KEY,
    parent_id integer REFERENCES parent ON DELETE SET DEFAULT ON UPDATE CASCADE
);

-- Full unique index on the FK column: one-to-one.
CREATE TABLE one_full (
    code integer UNIQUE REFERENCES parent (id)
);

-- Partial unique index: many-to-one.
CREATE TABLE one_partial (
    parent_id integer REFERENCES parent (id)
);
CREATE UNIQUE INDEX one_partial_idx ON one_partial (parent_id) WHERE parent_id > 0;

-- Expression unique index: many-to-one.
CREATE TABLE one_expr (
    parent_id integer REFERENCES parent (id)
);
CREATE UNIQUE INDEX one_expr_idx ON one_expr (parent_id + 0);

-- A cascade cycle: a delete in cycle_a removes rows in cycle_b, which
-- remove rows in cycle_a again. cycle_c is reached by two paths.
CREATE TABLE cycle_a (
    id integer PRIMARY KEY
);
CREATE TABLE cycle_b (
    id   integer PRIMARY KEY,
    a_id integer REFERENCES cycle_a (id) ON DELETE CASCADE
);
CREATE TABLE cycle_c (
    id   integer PRIMARY KEY,
    b_id integer REFERENCES cycle_b (id) ON DELETE CASCADE,
    a_id integer REFERENCES cycle_a (id) ON DELETE CASCADE
);
ALTER TABLE cycle_a ADD COLUMN c_id integer REFERENCES cycle_c (id) ON DELETE CASCADE;

-- Shadow tables of a virtual table stay hidden.
CREATE VIRTUAL TABLE docs USING fts5 (body);
