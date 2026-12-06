# Dovetail

Dovetail shows the schema of any PostgreSQL or SQLite database as a navigable diagram in your terminal, with every foreign key and its ON DELETE rule. Before you change code an AI wrote, press `x` on a table to see what a delete removes, nulls, or may be blocked by.

<!-- TODO: add a demo GIF here -->
![Dovetail demo](docs/demo.gif)

## Install

With Go:

```
go install github.com/awalvie/dovetail/cmd/dovetail@latest
```

With Nix:

```
nix run github:awalvie/dovetail
```

Or download a binary for Linux, macOS or Windows (amd64 or arm64) from the [releases page](https://github.com/awalvie/dovetail/releases). Check it against `checksums.txt`.

## Quick start

Try it with no database:

```
dovetail --demo
```

`--demo` uses a built-in SQLite copy of a sample schema. It works with every command: `dovetail --demo show users`.

## Connect

The database is the first of these:

1. The argument: a SQLite file, a `postgres://` URL or a keyword/value string.
2. `$DATABASE_URL`.
3. `DATABASE_URL` in `./.env`.

For PostgreSQL, the password comes from the URL, `PGPASSWORD` or `~/.pgpass`. If none has it, dovetail asks with no echo. `-w` never asks. `-W` always asks. Dovetail hides passwords in every error.

With no database set, in a terminal, dovetail opens the connection picker: `j`/`k` move, `enter` opens, `a` adds, `d` deletes, `q` quits. Saved connections live in `$XDG_CONFIG_HOME/dovetail/connections.json` (default `~/.config/dovetail/`), mode 0600. A saved connection never holds a password. It may have a `password_command` (PostgreSQL only). Dovetail runs it with `sh -c` and reads the password from stdout. It runs only for a connection in your own config file, and not if group or others can write that file. It times out after 30 s. It does not run on Windows. `-W` skips it, and if it fails dovetail asks for the password in a popup. `-w` and `-W` work in the picker too.

Name a table in a schema as `schema.table`. PostgreSQL 14 or later is needed.

## Keys

| Key | Action |
| --- | --- |
| `j` / `k` | Move or scroll |
| `g` / `G` | First or last |
| `/` | Filter the table list |
| `t` / `d` | Focus the list or the diagram |
| `h` `j` `k` `l` | Select a neighbour in the diagram |
| `Enter` | Centre on the selected neighbour |
| `Backspace` | Go back |
| `x` | Delete impact of the table (`Esc` closes) |
| `c` | Swap detail mode and diagram |
| `[` | Show or hide the list |
| `<space>` | Command menu |
| `?` | Help |
| `Tab` | Switch between the table view and the canvas |
| `q` | Quit |

In the canvas, `h` `j` `k` `l` move focus to the nearest table in that direction, `/` jumps to a table by name (`Enter` keeps, `Esc` cancels) and `Enter` opens the table view on the focused table. The canvas shows every table in layers, parents above children, with the name and row estimate. Only the focused table has edges, with `┼` at the parent end and `▼` at the child end (`+` and `v` in ASCII). The view pans to keep the focused table on screen.

The list hides below 100 columns. Below 80x24 dovetail says the terminal is too small. It uses the 16 ANSI colours. With `NO_COLOR` it uses ASCII marks.

## Commands

```
dovetail [postgres-url | sqlite-file]
dovetail show <table> [postgres-url | sqlite-file]
dovetail impact <table> [postgres-url | sqlite-file]
dovetail export --mermaid [postgres-url | sqlite-file]
```

- `dovetail` opens the terminal UI.
- `show` prints the columns of a table (name, type, nullable, primary key), its row estimate, and its relations: parents and children with ON DELETE rules, one-to-one links and broken keys.
- `impact` prints the delete impact of a table as a tree. A delete removes (CASCADE, followed down), nulls (SET NULL), sets to default (SET DEFAULT) or may be blocked by (NO ACTION, RESTRICT) each child. It marks tables with a delete trigger and skips keys that are not enforced. For SQLite it warns that `PRAGMA foreign_keys` is off by default.
- `export --mermaid` prints a Mermaid `erDiagram`: columns with PK and FK marks, and one relation per foreign key, labelled with the key columns. Views and partitions are left out.

Row estimates come from `sqlite_stat1` (SQLite) and `reltuples` (PostgreSQL; run `ANALYZE`). Without statistics the count is `?`. Dovetail never counts rows.

## Read-only

Dovetail reads the catalog in one read-only transaction. It never writes to your database.

The session read-only mode is a guard, not a security boundary. For a hard limit, connect with a database role that has only read rights.

A URL in the command line shows in `ps` for other users of the machine. Prefer `DATABASE_URL` or `~/.pgpass`.

## MySQL

Planned.

## Develop

```
nix develop             # Go, PostgreSQL 14 and 18, sqlite3, govulncheck, goreleaser
go test ./...
DOVETAIL_UPDATE=1 go test ./...   # rewrite golden files; review the diff
```

Test fixtures: `testdata/complex_sqlite.sql` is the SQLite copy of `testdata/complex.sql`. `testdata/edge_sqlite.sql` holds broken keys and unique-index edge cases. PostgreSQL tests start a throwaway server from `testdata/complex.sql` for each version in `$DOVETAIL_PG_BINS` (a path list; the dev shell sets it to 14 and 18), else for the server on PATH. All versions share the golden files. `testdata/complex_pg15.sql` and `testdata/complex_pg18.sql` load into extra databases on servers that are new enough (column-list SET NULL, NOT ENFORCED keys). The tests skip when no server is found, so run them in `nix develop`.

Release: push a tag `vX.Y.Z`. The `release` workflow runs GoReleaser. Test it with `goreleaser release --snapshot --clean`. When `go.mod` changes, update `vendorHash` in `flake.nix`: set it to `pkgs.lib.fakeHash`, run `nix build`, and copy the hash from the error.

## License

MIT. See [LICENSE](LICENSE).
