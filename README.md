# Dovetail

Dovetail shows the schema of a live database as a diagram in the terminal.

Work in progress. Today it has one command:

```
dovetail show <table> <sqlite-file>
```

It prints the columns of a table: name, type, nullable and primary key.

## Develop

```
nix develop             # Go, PostgreSQL, sqlite3, govulncheck
go test ./...
go test ./... -update   # rewrite golden files; review the diff
```

Test fixture: `testdata/complex_sqlite.sql` is the SQLite copy of `testdata/complex.sql`. Tests load it into a temp file.
