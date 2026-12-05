# Dovetail

Dovetail shows the schema of a live database as a diagram in the terminal.

Work in progress. Today it has one command:

```
dovetail show <table> [url-or-sqlite-file]
```

The database is the argument, else `$DATABASE_URL`, else `DATABASE_URL` in `./.env`. The argument is a SQLite file, a `postgres://` URL or a keyword/value DSN. For PostgreSQL, the password comes from the URL, `PGPASSWORD` or `~/.pgpass`; if none has it, dovetail asks with no echo. `-w` never asks. `-W` always asks. Dovetail hides passwords (including `password=` and `sslpassword=`) in every error.

It prints the columns of a table (name, type, nullable, primary key), its row estimate, and its relations: parents and children with ON DELETE rules, one-to-one links and broken keys.

Row estimates come from `sqlite_stat1` (run `ANALYZE`). Without statistics the count is `?`. Dovetail never counts rows.

## Develop

```
nix develop             # Go, PostgreSQL, sqlite3, govulncheck
go test ./...
go test ./... -update   # rewrite golden files; review the diff
```

Test fixture: `testdata/complex_sqlite.sql` is the SQLite copy of `testdata/complex.sql`. `testdata/edge_sqlite.sql` holds broken keys and unique-index edge cases. Tests load them into a temp file.
