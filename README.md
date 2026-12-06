<h1 align="center">dovetail</h1>

<p align="center">See the schema of a PostgreSQL or SQLite database as a diagram in your terminal.</p>

<p align="center">
  <a href="#install">Install</a> &nbsp;|&nbsp;
  <a href="#quick-start">Quick start</a> &nbsp;|&nbsp;
  <a href="#keys">Keys</a> &nbsp;|&nbsp;
  <a href="#commands">Commands</a> &nbsp;|&nbsp;
  <a href="docs/usage.md">Full reference</a>
</p>

<p align="center">
  <img src="assets/screenshots/table-view.png" alt="A table and its neighbours">
</p>

<table>
  <tr>
    <td width="33%" align="center"><img src="assets/screenshots/canvas.png" alt="The whole schema on a canvas"><br><sub>Canvas</sub></td>
    <td width="33%" align="center"><img src="assets/screenshots/impact.png" alt="What a delete removes, nulls or blocks"><br><sub>Delete impact</sub></td>
    <td width="33%" align="center"><img src="assets/screenshots/help.png" alt="Help"><br><sub>Help</sub></td>
  </tr>
</table>

Dovetail shows every table, foreign key and ON DELETE rule. Press `x` on a table to see what a delete there removes, nulls or is blocked by. It only reads: it never writes to your database.

## Install

**Nix**

```sh
nix run github:awalvie/dovetail
```

**Go**

```sh
go install github.com/awalvie/dovetail/cmd/dovetail@latest
```

Or get a binary for Linux, macOS or Windows from the [releases page](https://github.com/awalvie/dovetail/releases).

## Quick start

Try it on the built-in sample database:

```sh
dovetail --demo
```

Open your own database:

```sh
dovetail app.db                                  # SQLite file
dovetail postgres://me@localhost:5432/shop       # PostgreSQL 14 or later
dovetail                                         # $DATABASE_URL, ./.env, or the connection picker
```

The password comes from the URL, `PGPASSWORD` or `~/.pgpass`, else dovetail asks. Saved connections never hold a password. See [Connect](docs/usage.md#connect).

## Keys

`?` shows all keys.

| Key | Does |
|---|---|
| `j` `k` | Move down and up |
| `h` `j` `k` `l` | In the diagram: go to a neighbour table |
| `enter` | Go to the selected table |
| `/` | Filter the tables |
| `x` | Delete impact of the table |
| `c` | Columns, indexes and relations as text |
| `v` | Switch the table view and the canvas |
| `tab` | Next pane |
| `esc` | Back |
| `space` | Command menu |
| `q` | Quit |

## Commands

```sh
dovetail show users app.db           # columns and relations of a table
dovetail impact users app.db         # what a delete in a table removes, nulls or blocks
dovetail export --mermaid app.db     # the whole schema as a Mermaid diagram
```

## Develop

```sh
nix develop      # Go, PostgreSQL 14 and 18, sqlite3
go test ./...
dev/screenshots/make             # remake the README screenshots (uses VHS from nixpkgs)
```

See [Develop](docs/usage.md#develop) for golden files, fixtures and releases.

## License

MIT. See [LICENSE](LICENSE).
