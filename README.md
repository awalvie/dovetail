# Dovetail

Dovetail shows the schema of a live database as a diagram in the terminal.

Work in progress. Today it opens a table list with detail mode, and has three plain-text commands:

```
dovetail [postgres-url | sqlite-file]
dovetail show <table> [postgres-url | sqlite-file]
dovetail impact <table> [postgres-url | sqlite-file]
dovetail export --mermaid [postgres-url | sqlite-file]
```

`dovetail` with no command opens the TUI. The list shows tables by schema, with `◆N` for a hub table (more than 5 children), `~rows` or `?`, partitions folded as `×N`, views marked `view`, and isolated tables last. The right pane shows the diagram of the focused table: parents on the left, children on the right, the ON DELETE rule on each edge. Detail mode (`c`) shows columns (`?` is nullable), indexes, enum values, CHECKs, parents and children.

Diagram marks: `┼` at a parent end when the key is NOT NULL, `○┼` when it can be NULL; `<` at a child end, `○<` when the key can be NULL, `┼` for a one-to-one key. A composite key is one edge labelled `(a, b)`. A self reference is a loop on the focused table. A side with more than 5 neighbours is a list box, one row per key, sorted by ON DELETE rule. Below 90 columns neighbours are one-line chips and the type column goes. The focused table keeps its full width first; edge labels (cut to short forms) and neighbour boxes shrink before it.

Keys: `j`/`k` move or scroll, `g`/`G` first or last, `/` filter, `t`/`d` focus the list or the diagram. In the diagram `h`/`j`/`k`/`l` select a neighbour, `Enter` centres on it, `Backspace` goes back (the title shows the path). Also `x` delete impact (Esc closes it), `c` swap detail mode and diagram, `[` show or hide the list, `<space>` command menu, `?` help, `q` quit. The footer shows only keys that work now. The list hides below 100 columns. Below 80x24 dovetail says the terminal is too small. It uses the 16 ANSI colours; with `NO_COLOR` it uses ASCII marks.

`impact` prints the delete impact of a table: a tree of the child tables that a delete removes (CASCADE, followed down), nulls (SET NULL, with columns), sets to default (SET DEFAULT) or may block (NO ACTION, RESTRICT). It keeps every path, stops where a path returns to a table above it, marks tables that run a trigger on delete, and skips keys that are not enforced. It ends with a note on what it cannot know. For SQLite it warns that `PRAGMA foreign_keys` is off by default. `x` shows the same tree in the TUI.

`export --mermaid` prints the tables as a Mermaid `erDiagram`: columns with PK and FK marks, and one relation per foreign key. The parent end is `||` when the key is required and `|o` when it can be NULL. The child end is `o{`, or `o|` for a one-to-one link. Views and partitions are left out.

The flag `--demo` works with every command. It uses a built-in SQLite copy of the sample schema, with no database and no network: `dovetail --demo show users`.

The database is the argument, else `$DATABASE_URL`, else `DATABASE_URL` in `./.env`. The argument is a SQLite file, a `postgres://` URL or a keyword/value DSN. For PostgreSQL, the password comes from the URL, `PGPASSWORD` or `~/.pgpass`; if none has it, dovetail asks with no echo. `-w` never asks. `-W` always asks. Dovetail hides passwords (including `password=` and `sslpassword=`) in every error.

With no argument, no `$DATABASE_URL` and no `.env`, and in a terminal, dovetail opens the connection picker: `j`/`k` move, `enter` opens, `a` adds, `d` deletes, `q` quits. Saved connections live in `$XDG_CONFIG_HOME/dovetail/connections.json` (default `~/.config/dovetail/`), file mode 0600 in a 0700 folder. Each has a name, a URL or file, and an optional `password_command`. A saved connection never holds a password: dovetail cuts it from a pasted URL. A `password_command` (PostgreSQL only) runs with `sh -c` and its stdout is the password, with the trailing newline cut. It runs only for a connection in your own config file, and not if that file is writable by group or others. It times out after 30 s. Dovetail does not show its stderr. Without a terminal, dovetail prints the usage error as before.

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
