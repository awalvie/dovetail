# Dovetail

Dovetail shows the schema of a live database as a diagram in the terminal.

Work in progress. Today it has one command:

```
dovetail show <table> [postgres-url | sqlite-file]
```

The database is the argument, else `$DATABASE_URL`, else `DATABASE_URL` in `./.env`. The argument is a SQLite file, a `postgres://` URL or a keyword/value DSN. For PostgreSQL, the password comes from the URL, `PGPASSWORD` or `~/.pgpass`; if none has it, dovetail asks with no echo. `-w` never asks. `-W` always asks. Dovetail hides passwords (including `password=` and `sslpassword=`) in every error.

A `postgres://` URL reads PostgreSQL 14+ from `pg_catalog`, in one read-only transaction. Name a table in a schema as `schema.table`.

It prints the columns of a table (name, type, nullable, primary key), its row estimate, and its relations: parents and children with ON DELETE rules, one-to-one links and broken keys.

Row estimates come from `sqlite_stat1` for SQLite and `reltuples` for PostgreSQL (run `ANALYZE`). Without statistics the count is `?`. A partitioned table sums its partitions, which it folds into one entry. Dovetail never counts rows.

## Develop

```
nix develop             # Go, PostgreSQL, sqlite3, govulncheck
go test ./...
go test ./... -update   # rewrite golden files; review the diff
```

Test fixture: `testdata/complex_sqlite.sql` is the SQLite copy of `testdata/complex.sql`. `testdata/edge_sqlite.sql` holds broken keys and unique-index edge cases. Tests load them into a temp file.

PostgreSQL tests start a throwaway server (unix socket, no Docker) from `testdata/complex.sql`. They skip when `initdb` is not on PATH, so run them in `nix develop`.
