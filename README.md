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

With no database set, in a terminal, dovetail opens the connection picker: `j`/`k` move, `enter` opens, `a` adds, `e` edits, `d` deletes, `q` quits. `e` opens the add form with the saved name, URL and password command; the form never holds a password. Saved connections live in `$XDG_CONFIG_HOME/dovetail/connections.json` (default `~/.config/dovetail/`), mode 0600. A saved connection never holds a password. It may have a `password_command` (PostgreSQL only). Dovetail runs it with `sh -c` and reads the password from stdout. It runs only for a connection in your own config file, and not if group or others can write that file. It times out after 30 s. It does not run on Windows. `-W` skips it, and if it fails dovetail asks for the password in a popup. `-w` and `-W` work in the picker too.

Name a table in a schema as `schema.table`. PostgreSQL 14 or later is needed.

## Keys

| Key | Action |
| --- | --- |
| `j` / `k` | Move or scroll |
| `g` / `G` | First or last |
| `/` | Filter the table list |
| `t` / `d` / `Tab` | Focus the list or the diagram (`Tab` swaps them) |
| `Enter`, `l` | In the list: focus the diagram |
| `h` `j` `k` `l` | Select a neighbour in the diagram. `h` with no parent goes back to the list |
| `Enter` | Centre on the selected neighbour |
| `Esc`, `Backspace` | Step back: close a popup or the delete impact, clear the filter, leave the canvas, or go to the table before the last move. Table view and canvas share one path |
| `x` | Delete impact of the table (`Esc` or `q` closes) |
| `c` | Swap detail mode and diagram |
| `[` | Show or hide the list |
| `<space>` | Command menu |
| `?` | Help |
| `v` | Switch between the table view and the canvas |
| `Ctrl+O` | Back to the connection picker (when dovetail started from the picker, or you have saved connections) |
| `q` | Quit. In the delete impact and the canvas it steps back instead |

On the canvas screen, from 100 columns, the left pane shows the Tables list over a Neighbours box, as in the table view. `Tab` gives the keyboard to Tables, then Neighbours, then the canvas; the pane with the keyboard has the heavy border and the footer shows only its keys. One table is focused: the list cursor, the canvas and the Neighbours box agree. `j`/`k` in Tables move the focus and the canvas follows. `Enter` in Tables or Neighbours focuses that table on the canvas and gives it the keyboard. `/` in Tables filters the list only; the canvas keeps all tables. Neighbours lists `↑` parents, `↻` a loop and `↓` children, with `×2` when two keys join the same pair, up to 40% of the pane high. A click on a row selects it. Under 100 columns there is no left pane; `t` opens Tables and Neighbours full screen and `Enter` or `Esc` closes them.

In the canvas pane:

| Key | Action |
| --- | --- |
| `h` `j` `k` `l` | Focus the nearest table that shares an edge in that direction, else the nearest table. The opposite key goes back |
| `H` `J` `K` `L`, `Shift`+arrows | Pan half a screen. Focus stays |
| `0` | Centre on the focused table |
| `/` | Jump to a table by name (`Enter` keeps, `Esc` cancels; the footer shows what you typed and "no match") |
| `Enter`, `Esc`, `Backspace`, `v`, `q` | Back to the table view (with the keyboard in the canvas pane) |
| `x` / `c` | Table view with the delete impact / the detail of the focused table |

The canvas shows every table as a box of two lines in layers, parents above children. The name is in the top border and the row estimate, when known, is dim in the bottom border. The focused table has a heavy border and a `▶` before its name (`>` in ASCII). Its edges are bright; lines join the boxes and have no arrowheads or end marks. Two foreign keys between the same two tables draw as one edge with a label `×2` (`x2` in ASCII), left out when there is no room. Every other edge is dim; with `NO_COLOR` they are left out. The border shows, dim, how many edges of the focused table leave the view on a side (`◂ +5`, `+6 ▸`, `▴ +2`, `+9 ▾`). When none leaves but the canvas goes on, a plain mark `◂ ▸ ▴ ▾` (`< > ^ v` in ASCII) shows it. The title is `Canvas` and, dim, the parent and child counts; under 100 columns, or with the list hidden, it is `▶ name` and the counts. The view stays still until the focused box comes within 2 rows or 4 columns of the edge, then it moves the least that restores that room; `0` centres. A move adds a step to the path that `Esc` and `Backspace` walk back in the table view.

Mouse: in the canvas the wheel pans (`Shift`+wheel or a sideways wheel pans sideways), a drag pans and a click focuses a box. In the table list the wheel moves the cursor and a click selects a row.

Marks in the table view and the Tables list:

- `?` a column or key that can be NULL. `uniq` a column that is unique alone. `1:1` a one-to-one key: a full unique index or the primary key covers exactly the key columns (a partial index does not count).
- `removes`, `nulls`, `sets default`, `blocks` say what a delete of the parent does to the child rows (CASCADE, SET NULL, SET DEFAULT, and NO ACTION or RESTRICT). ` (deferred)` follows when the key is deferrable (PostgreSQL only). Detail mode shows ON UPDATE when it is not NO ACTION.
- `↻ self` a table that refers to itself (`o self` in ASCII).
- Parents sit left of the focused table (above it on the canvas) and children right (below it). A list box counts child tables, not keys, and ends with `↓ N more` when the pane cuts rows.
- The Tables list shows a dim `16 children` for a table with children, `16 ch` when that does not fit, and nothing when that does not fit.

The list hides below 100 columns; `t` or `[` then shows it across the whole screen, and `Enter` or `l` closes it. A diagram smaller than its pane sits in the middle of it. Below 80x24 dovetail says the terminal is too small. It uses the 16 ANSI colours. With `NO_COLOR` it uses ASCII marks.

## Commands

```
dovetail [postgres-url | sqlite-file]
dovetail show <table> [postgres-url | sqlite-file]
dovetail impact <table> [postgres-url | sqlite-file]
dovetail export --mermaid [postgres-url | sqlite-file]
```

- `dovetail` opens the terminal UI.
- `show` prints the columns of a table (name, type, nullable, primary key), its row estimate, and its relations: parents and children with ON DELETE rules, one-to-one links and broken keys.
- `impact` prints the delete impact of a table as a tree. A delete removes (CASCADE, followed down), nulls (SET NULL), sets to default (SET DEFAULT) or may be blocked by (NO ACTION, RESTRICT) each child. It marks tables with a delete trigger and skips keys that are not enforced. A note says once that "may block" means NO ACTION unless the line says RESTRICT. For SQLite it warns that `PRAGMA foreign_keys` is off by default.
- `export --mermaid` prints a Mermaid `erDiagram`: columns with PK and FK marks, and one relation per foreign key, labelled with the key columns. Views and partitions are left out.

Row estimates come from `sqlite_stat1` (SQLite) and `reltuples` (PostgreSQL; run `ANALYZE`). Without statistics dovetail shows no count. Dovetail never counts rows.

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
