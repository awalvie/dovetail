# Read pg_catalog, not information_schema

Dovetail reads the PostgreSQL schema from `pg_catalog`. `information_schema` is the SQL standard, but it does not show materialized views, it hides objects the role has no privilege on, and it does not keep the column order of composite foreign keys. Dovetail needs all three to draw a correct diagram, so it accepts the PostgreSQL-specific queries.
