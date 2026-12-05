# Connections and credentials in terminal database clients

Research date: 2026-12-06. All source links are permalinks to the default
branch at that date. "Not confirmed" means no primary source showed the fact.

## Summary

| Tool | Connection sources (high to low precedence) | Saved-connection file | Password handling |
| --- | --- | --- | --- |
| sqlit | URL arg or `-c NAME`; `connect` subcommand flags; picker in the TUI. No `DATABASE_URL`. | `$XDG_CONFIG_HOME/sqlit/connections.json` (JSON, versioned) | OS keyring by default. Also `password_command`, prompt, opt-in plaintext `credentials.json`. |
| lazysql | URL arg; picker over saved connections | `$XDG_CONFIG_HOME/lazysql/config.toml` (TOML); project `.lazysql.toml` | Plain text inside the URL. `${env:VAR}` interpolation. `lib/pq` reads `PG*` and `~/.pgpass`. |
| Harlequin | CLI options and conn string; `PG*` env (Postgres adapter); TOML profile | `harlequin.toml` / `.harlequin.toml` / `pyproject.toml` / `$XDG_CONFIG_HOME/harlequin/config.toml` (TOML) | Plain text in profile, or `${VAR}` interpolation. libpq `passfile` option. |
| gobang | Config file only (`-c` picks the file) | `~/.config/gobang/config.toml` (TOML) | Plain text `password` field. Empty if absent. |
| pgcli | URL / conninfo / `-D alias` / `PGSERVICE` / flags; `PG*` env | `$XDG_CONFIG_HOME/pgcli/config` (INI, `[alias_dsn]`) | URL, `PGPASSWORD`, OS keyring (on by default), libpq `~/.pgpass`, prompt on auth failure. |
| usql | DSN arg; `USQL_DSN`; named connection | `$XDG_CONFIG_HOME/usql/config.yaml` (YAML, `connections:`) | URL, `password_command` (per connection or global), pgx reads `~/.pgpass`, prompt. No keyring. |
| rainfrog | `--url`; `DATABASE_URL` (env, then `.env`); flags; picker | `$XDG_CONFIG_HOME/rainfrog/rainfrog_config.toml` (TOML, `[db]`) | Prompt, then optional OS keychain. Plain text inside `connection_string`. |
| dblab (extra) | `--url` / flags; `DATABASE_URL` and `DB_*` env; `--config` YAML; `connect` picker | `.dblab.yaml` (YAML) and `$XDG_CONFIG_HOME/dblab/dblab.json` (JSON profiles) | Plain text in YAML; profiles keep passwords in OS keyring. |

## sqlit

Python TUI (Textual). Repo: https://github.com/Maxteabag/sqlit

### Connection sources

- Run `sqlit` with no arguments to pick a saved connection in the UI ([README](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L120-L124)).
- `sqlit -c NAME` opens a saved connection. `sqlit postgresql://...` or `sqlit sqlite:///path` opens a URL. The URL scheme selects the database type ([README](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L139-L174)).
- `sqlit connect <type> ...` opens a temporary connection. sqlit does not save it ([README](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L168-L169)).
- `sqlit connections add|list|delete` manages saved connections from the CLI ([README](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L149-L187)).
- GitHub code search found no `DATABASE_URL`, `PGPASSWORD` or `pgpass` in the repo. Support for them is not confirmed.

### Saved connections

- Directory: `$SQLIT_CONFIG_DIR`, else `$XDG_CONFIG_HOME/sqlit`, else `~/.config/sqlit`. sqlit moves a legacy `~/.sqlit` into place ([store.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/shared/core/store.py#L25-L50)).
- File: `connections.json`, a versioned JSON object, version 2 ([connections.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/store/connections.py#L18-L38), [L129-L133](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/store/connections.py#L129-L133)).
- The index file never holds passwords. `to_dict(include_passwords=False)` sets `password` to null and strips the password from `connection_url` ([connections.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/store/connections.py#L245-L255), [config.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/domain/config.py#L347-L384)).

Schema shape, from `to_dict` ([config.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/domain/config.py#L347-L384)):

```json
{
  "version": 2,
  "connections": [
    {
      "name": "ProdDB",
      "db_type": "postgresql",
      "connection_url": null,
      "folder_path": null,
      "options": {},
      "extra_options": {},
      "endpoint": {
        "kind": "tcp",
        "host": "prod.example.com",
        "port": "5432",
        "database": "app",
        "username": "dbuser",
        "password": null,
        "password_command": "op read 'op://Work/prod-db/password'"
      },
      "tunnel": { "enabled": true, "host": "ssh.example.com", "username": "sshuser", "auth_type": "key" }
    }
  ]
}
```

A file connection uses `"endpoint": {"kind": "file", "path": "/path/db.sqlite"}`.

### Passwords

- Default: the OS keyring, service name `sqlit` ([credentials.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/app/credentials.py#L1-L27), [README FAQ](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L274-L276)).
- Backend choice ([credentials.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/app/credentials.py#L457-L476)):
  1. Setting `allow_plaintext_credentials: true` selects `credentials.json` in the config dir. The file has mode 0600 ([L401-L409](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/app/credentials.py#L401-L409)).
  2. Else, the keyring, if a probe succeeds.
  3. Else, an in-memory store. Passwords last for the session only.
- `password_command`: sqlit runs it through the shell and uses stripped stdout. The timeout is 30 s. A non-zero exit is an error ([password_command.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/domain/password_command.py#L12-L35), [README](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L164-L166)). SSH tunnels have their own `ssh_password_command` ([config.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/domain/config.py#L325-L333)).
- If a connection has a `password_command`, sqlit does not read the keyring for it ([connections.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/store/connections.py#L144-L163)).
- Prompt: sqlit prompts when the password is null and no command is set. File databases and some auth types never prompt ([passwords.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/domain/passwords.py#L9-L51)).

### Notable

- Docker discovery: sqlit lists running database containers. It reads credentials from the container environment variables ([docker_detector.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/discovery/docker_detector.py#L221-L236), [L300-L317](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/discovery/docker_detector.py#L300-L317)).
- SSH tunnels with password or key auth, as an optional `ssh` extra ([README](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/README.md#L328-L343)).
- Cloud discovery modules for AWS, Azure and GCP exist in the tree ([discovery/cloud](https://github.com/Maxteabag/sqlit/tree/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/discovery/cloud)).
- A general read-only connection flag: not confirmed.

## lazysql

Go TUI (tview). Repo: https://github.com/jorgerojas26/lazysql

### Connection sources

- `lazysql [connection_url]` connects at once. With no argument, lazysql starts in picker mode ([main.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/main.go#L34-L51), [L84-L94](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/main.go#L84-L94)).
- The picker shows saved connections. Press `n` to add one with a name and a URL ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L438-L449)).
- `--config` selects another config file ([main.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/main.go#L45)).
- No `DATABASE_URL` support found by code search. Not confirmed.

### Saved connections

- Global file: `$XDG_CONFIG_HOME/lazysql/config.toml`. Without XDG: `~/.config/lazysql/config.toml` on Linux, `~/Library/Application Support/lazysql/config.toml` on macOS ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L143-L153), [config.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/app/config.go#L49-L72)).
- Project file: `.lazysql.toml`, found by a walk up to the git root. Its `[[database]]` list replaces the global list ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L316-L346)).
- A connection has `Name`, `URL`, or split fields `Provider`, `Username`, `Password`, `Hostname`, `Port`, `DBName`, `URLParams` ([models.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/models/models.go#L66-L80)).

```toml
[[database]]
Name = 'Production database'
Provider = 'postgres'
DBName = 'foo'
URL = 'postgres://${env:DB_USER}:${env:DB_PASSWORD}@localhost:${port}/foo'
ReadOnly = true
Commands = [
  { Command = 'ssh -tt remote-bastion -L ${port}:localhost:5432', WaitForPort = '${port}' },
]
```

(Merged from [README example](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L158-L175) and [env section](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L721-L738).)

### Passwords

- Default: plain text inside `URL` or the `Password` field.
- `${env:VAR}` expands an environment variable at load time. An undefined variable becomes an empty string ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L721-L738), [config.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/app/config.go#L231-L240)).
- On save, lazysql keeps `${env:...}` placeholders in fields you did not change. It does not write the expanded secret back ([config.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/app/config.go#L292-L293), [README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L344)).
- `Commands` with `SaveOutputTo` store a command's stdout in a variable for the URL ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L698-L700)). This can act as a password command, but the README does not present it so.
- The Postgres driver is `lib/pq` ([postgres.go](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/drivers/postgres.go#L11-L13)). `lib/pq` reads `PG*` variables and `~/.pgpass` ([lib/pq connector.go](https://github.com/lib/pq/blob/v1.10.9/connector.go#L61), [conn.go](https://github.com/lib/pq/blob/v1.10.9/conn.go#L231-L236)). lazysql does not document this.
- Keyring: none found. Interactive password prompt: not confirmed.

### Notable

- `ReadOnly = true` per connection, or `--read-only` on the CLI. It blocks mutation queries ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L189), [L433-L436](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L433-L436)).
- Pre-connect `Commands` open SSH tunnels or `kubectl port-forward`. `${port}` gives a random free port ([README](https://github.com/jorgerojas26/lazysql/blob/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f/README.md#L672-L719)).

## Harlequin

Python TUI (Textual) with adapter plug-ins. Repo: https://github.com/tconbeer/harlequin. Docs: https://harlequin.sh/docs.

### Connection sources

- `harlequin [OPTIONS] [CONN_STR]...`. Options include adapter options such as `-h`, `-U`, `--password` ([README](https://github.com/tconbeer/harlequin/blob/96c2b011247b1a9a011b21c3cb7afe9e358353e5/README.md#L74-L80), [Postgres docs](https://github.com/tconbeer/harlequin-web/blob/f61c3504695394f7e2d0f5afd61203ab2c936b2d/src/docs/postgres/index.md)).
- The Postgres adapter reads the standard `PG*` variables. CLI options override them ([Postgres docs](https://harlequin.sh/docs/postgres/index)).
- Profiles in config files hold options. `--profile NAME` selects one, or `default_profile` applies. CLI options override profile values ([profiles docs](https://harlequin.sh/docs/config-file/profiles)).
- No interactive connection picker. `harlequin --config` starts a wizard that writes profiles ([creating-config docs](https://harlequin.sh/docs/config-file/creating-config)).

### Saved connections

Harlequin merges all files it finds. Earlier entries win ([discovery docs](https://harlequin.sh/docs/config-file/discovery)):

1. `--config-path`, or `$HARLEQUIN_CONFIG_PATH`.
2. `harlequin.toml`, `.harlequin.toml` or `pyproject.toml` in the working directory.
3. `harlequin.toml`, `.harlequin.toml` or `config.toml` in the user config dir. On Linux: `$XDG_CONFIG_HOME/harlequin/` or `~/.config/harlequin/`.
4. The same names in `~`.

The code uses `platformdirs.user_config_path` ([config.py](https://github.com/tconbeer/harlequin/blob/96c2b011247b1a9a011b21c3cb7afe9e358353e5/src/harlequin/config.py#L69)).

```toml
default_profile = "local-postgres"

[profiles.local-postgres]
adapter = "postgres"
host = "localhost"
user = "postgres"
password = "${PGPASSWORD_LOCAL}"
dbname = "postgres"
port = 5432
read_only = true
```

(Adapted from the [schema docs](https://harlequin.sh/docs/config-file/creating-config); the docs example has a literal password.)

### Passwords

- Plain text `password` in the profile is valid ([schema docs](https://harlequin.sh/docs/config-file/creating-config)).
- String values can name environment variables: `${MYPASSWORD}`, or `${MYHOST:-localhost}` with a default. Values that an adapter marks secret are masked in output ([README](https://github.com/tconbeer/harlequin/blob/96c2b011247b1a9a011b21c3cb7afe9e358353e5/README.md#L122)).
- The Postgres adapter accepts a libpq `passfile` option ([Postgres docs](https://harlequin.sh/docs/postgres/index)). The adapter uses `psycopg`, which uses libpq. libpq reads `~/.pgpass` by default ([libpq docs](https://www.postgresql.org/docs/current/libpq-pgpass.html)).
- Keyring: code search found no `keyring`. Interactive prompt: code search found no `getpass`. Both not confirmed.

### Notable

- `--read-only` (profile key `read_only`) asks the database to refuse writes. It refuses to start if the adapter cannot enforce it ([README](https://github.com/tconbeer/harlequin/blob/96c2b011247b1a9a011b21c3cb7afe9e358353e5/README.md#L139)).
- The companion CLI `hsql` reads the same files ([README](https://github.com/tconbeer/harlequin/blob/96c2b011247b1a9a011b21c3cb7afe9e358353e5/README.md#L122-L139)).

## gobang

Rust TUI. Repo: https://github.com/TaKO8Ki/gobang. Last commit: 2023-01-25 ([commits](https://github.com/TaKO8Ki/gobang/commits/main)).

### Connection sources

- Config file only. `-c, --config-path` selects the file. To add a connection, you edit the file ([README](https://github.com/TaKO8Ki/gobang/blob/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1/README.md#L86-L106)).
- The TUI lists the configured connections. Press `c` to focus them ([README keymap](https://github.com/TaKO8Ki/gobang/blob/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1/README.md#L108-L121)).
- No URL argument and no env variables found.

### Saved connections

- `~/.config/gobang/config.toml` on Linux and macOS, `%APPDATA%/gobang/config.toml` on Windows ([README](https://github.com/TaKO8Ki/gobang/blob/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1/README.md#L123-L130)). On Linux the code uses `dirs_next::config_dir()`, which follows `$XDG_CONFIG_HOME` ([config.rs](https://github.com/TaKO8Ki/gobang/blob/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1/src/config.rs#L292-L302)).

```toml
[[conn]]
type = "postgres"
user = "root"
host = "localhost"
port = 5432
password = "password"
database = "bar"
name = "postgres Bar DB"

[[conn]]
type = "sqlite"
path = "/path/to/baz.db"
```

([README](https://github.com/TaKO8Ki/gobang/blob/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1/README.md#L132-L160))

### Passwords

- Plain text `password` field. If absent, gobang uses an empty password in the URL ([config.rs](https://github.com/TaKO8Ki/gobang/blob/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1/src/config.rs#L234-L237)).
- Prompt, keyring, password command: none found.
- `~/.pgpass` through the `sqlx` driver: not confirmed.

### Notable

- No read-only flag, Docker discovery or SSH tunnel found.

## pgcli

Python REPL for Postgres. Repo: https://github.com/dbcli/pgcli

### Connection sources

The CLI picks one path, in this order ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L1866-L1922)):

1. `-D alias`: a URL from `[alias_dsn]` in the config.
2. An argument with `://`: a URI.
3. An argument with `=`: a libpq conninfo string.
4. `service=NAME` or `$PGSERVICE`: a `pg_service.conf` entry.
5. Else: `-h`, `-p`, `-U`, `-d` flags and positional `DBNAME USERNAME`.

- pgcli supports the psql variables such as `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`, and the `PGSSL*` set ([README](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/README.rst#L112-L122)).
- No `DATABASE_URL` support found in `main.py`.
- No interactive picker. `--list-dsn` prints the aliases ([README](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/README.rst#L96-L99)).

### Saved connections

- `$XDG_CONFIG_HOME/pgcli/config`, else `~/.config/pgcli/config`. pgcli creates it on first run ([config.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/config.py#L10-L14), [README](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/README.rst#L146-L148)).
- Format: INI (configobj). Connections are URL aliases ([pgclirc](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/pgclirc#L254-L265)):

```ini
[main]
keyring = True

[alias_dsn]
prod = postgresql://app@db.example.com:5432/app

[dsn ssh tunnels]
^prod$ = myuser@bastion.example.com:22
```

### Passwords

Order in `connect()` ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L749-L800)):

1. A password in the URI or DSN.
2. `$PGPASSWORD`, unless the DSN has a password or `-W` is set.
3. `-W` forces a prompt before the first attempt.
4. The OS keyring, key `user@host@port`. `keyring = True` is the default ([pgclirc](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/pgclirc#L208-L209)).
5. Connect. libpq can then use `~/.pgpass`. pgcli keeps the original host for the `.pgpass` lookup when it tunnels ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L852-L855)).
6. On "no password supplied" or "password authentication failed", pgcli prompts once and retries. `-w` disables the prompt ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L790-L800), [L860-L897](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L860-L897)).
7. After success, pgcli saves the password to the keyring if keyring is on ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L898-L899)).

- Password command: none found.

### Notable

- SSH tunnels: `--ssh-tunnel`, plus `[ssh tunnels]` (host regex) and `[dsn ssh tunnels]` (alias regex) ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L809-L855), [pgclirc](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/pgclirc#L279-L286)).
- Supports `pg_service.conf` through `PGSERVICE`, `PGSERVICEFILE`, `PGSYSCONFDIR` ([main.py](https://github.com/dbcli/pgcli/blob/8b3b281fc692f5732a262b3aa95d57add8fea438/pgcli/main.py#L2277-L2284)).

## usql

Go universal SQL REPL. Repo: https://github.com/xo/usql

### Connection sources

- DSN on the command line, or a named connection from `config.yaml` ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L715-L726)).
- `USQL_DSN` when the command line names no DSN. It holds a DSN or a connection name. usql removes it from its own environment after it reads it ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L590-L606)).
- "`usql` has no environment variable for the password alone" ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L606)).
- No `DATABASE_URL`. No picker; `\c NAME` switches connection in the REPL.

### Saved connections

- Order: `--config`, then `$USQL_CONFIG`, then `$XDG_CONFIG_HOME/usql/config.yaml` (default `~/.config/usql/config.yaml`). macOS uses `~/Library/Application Support/usql/` ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L1081-L1096)).
- `connections:` entries are a URL, a driver plus parameters, or a map of URL parts ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L1156-L1169)).
- usql no longer reads `~/.usqlpass` ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L2163-L2166)).

```yaml
usql:
  password_command: pass show databases/default
connections:
  my_pg: postgres://app@localhost/app
  ora-prod:
    protocol: oracle
    username: system
    hostname: ora-prod.example.com
    port: 1521
    database: free
    password_command: op read op://Databases/ora-prod/password
```

([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L1171-L1190))

### Passwords

- A password inside the URL, or in a connection map, is valid ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L1118-L1127)).
- `password_command` ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L1171-L1218)):
  - Per connection, or global `usql.password_command`. Per connection wins.
  - Runs only when the URL has no password. Never for SQLite files, `dbfwd` connections, or driver-plus-parameters entries.
  - Runs through the shell. Gets the URL parts on stdin as `KEY=VALUE` lines, like git credential helpers.
  - The first stdout line is the password. Timeout 10 s.
  - On failure or empty output, usql connects with no password.
- `-W` forces a prompt. `-w` never prompts ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L490-L494)).
- The default Postgres driver is `pgx` ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L264)). pgx reads `PG*` variables and `.pgpass` when no password is set ([pgconn config.go](https://github.com/jackc/pgx/blob/v5.13.0/pgconn/config.go#L267), [L648](https://github.com/jackc/pgx/blob/v5.13.0/pgconn/config.go#L648), [L739-L748](https://github.com/jackc/pgx/blob/v5.13.0/pgconn/config.go#L739-L748)).
- Keyring: none.

### Notable

- Kubernetes: `k://svc.ns/db` URLs start `kubectl port-forward`. `dbfwd` reads the password from the operator Secret ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L608-L660)).
- `\begin -read-only` starts a read-only transaction ([README](https://github.com/xo/usql/blob/430c93f0a2c77d76992b080c1ef973ce7e263256/README.md#L1002)). A global read-only flag: not confirmed.

## rainfrog

Rust TUI (ratatui). Repo: https://github.com/achristmascarl/rainfrog

### Connection sources

Order ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L382-L388), [main.rs](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/src/main.rs#L58-L110)):

1. `--url`.
2. `$DATABASE_URL`. rainfrog loads `.env` from the current or a parent directory first ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L284-L288), [main.rs](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/src/main.rs#L133-L135)).
3. CLI fields (`--driver`, `--host`, `--username`, ...). Missing fields are prompted; empty input falls back to env variables ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L250-L265)).
4. Config file: the `default = true` connection, else a selection prompt ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L389-L392)).

In code, a URL from `--url` or `DATABASE_URL` wins over the split CLI fields ([main.rs](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/src/main.rs#L78-L82)).

### Saved connections

- `rainfrog_config.toml` in the `directories` config dir. On Linux: `$XDG_CONFIG_HOME/rainfrog` or `~/.config/rainfrog`. `$RAINFROG_CONFIG` overrides the directory ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L332-L352)).

```toml
[db]
postgres-local = { host = "localhost", driver = "postgres", port = 5432, database = "postgres", username = "postgres", default = true }
postgres-dev = { connection_string = "postgresql://postgres:test123@127.0.0.1:5432", driver = "postgres" }
sqlite-disk = { connection_string = "sqlite://./my_database.db", driver = "sqlite" }
```

([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L370-L380))

### Passwords

- Raw `connection_string`: the password is plain text in the string. rainfrog does not prompt ([main.rs](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/src/main.rs#L95-L101)).
- Structured entry: rainfrog prompts for the password. You can save it in the OS keychain ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L389-L400)).
- Linux: Secret Service, then the kernel keyring (cleared on reboot), then session only ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L396-L398)).
- `-R, --reenter-password` deletes the saved password and prompts again ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L238), [L399-L400](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L399-L400)).
- Password command, `~/.pgpass`: not confirmed.

### Notable

- No read-only flag found. `F7` bypasses the query parser ("cannot rollback, no validation") ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L476)).
- A Docker image takes connection options as env variables ([README](https://github.com/achristmascarl/rainfrog/blob/aea83ec9eb29bbd56482a03cbf3180e72d3950bb/README.md#L290-L326)).

## dblab (extra)

Go TUI built on Bubble Tea, so close to dovetail's stack. Repo: https://github.com/danvergara/dblab

### Connection sources

- `--url`, or split flags (`--host`, `--user`, `--pass`, `--db`, `--driver`, ...) ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L115-L153)).
- Empty options fall back to `DATABASE_URL`, `DB_DRIVER`, `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SCHEMA` ([command.go](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/pkg/command/command.go#L46-L60)).
- `--config [--cfg-name NAME]` reads `.dblab.yaml`. It looks in `$XDG_CONFIG_HOME`, `$HOME` and the current directory ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L297-L313)).
- `dblab connect` opens a picker over saved profiles ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L509-L524)).

### Saved connections

- Two stores. `.dblab.yaml` holds a `database:` list, with plain text passwords ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L360-L380)).
- `--save-as NAME` writes a profile to `$XDG_CONFIG_HOME/dblab/dblab.json` without passwords ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L493-L545)):

```json
{
  "profiles": {
    "myprofile": {
      "host": "localhost", "port": "5432", "db": "users",
      "user": "postgres", "schema": "public", "driver": "postgres"
    }
  }
}
```

### Passwords

- Profiles: database and SSH passwords go to the OS keyring (`zalando/go-keyring`) ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L497-L507), [go.mod](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/go.mod)).
- YAML config: plain text `password`. Env: `DB_PASSWORD`.
- Postgres driver: `lib/pq` ([go.mod](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/go.mod)), so `PG*` and `~/.pgpass` apply as for lazysql. dblab does not document this.
- Prompt, password command: not confirmed.

### Notable

- `--readonly` or `readonly: true` forces a read-only session on PostgreSQL, MySQL, SQLite, Oracle and SQL Server ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L203-L220)).
- SSH tunnels with password or key ([README](https://github.com/danvergara/dblab/blob/2f3ca21e72f0460820abda7a21b6183ddeb6d295/README.md#L244-L295)).

## Implications for dovetail

### Common patterns

- **URL first.** Every tool except gobang takes a URL or DSN on the command line. The URL wins over all other sources.
- **`DATABASE_URL` is common but not universal.** rainfrog and dblab read it. pgcli, Harlequin and lazysql do not. usql uses its own `USQL_DSN`. rainfrog also reads it from `.env`.
- **`PG*` variables and `~/.pgpass` come from the driver.** pgcli, Harlequin and usql get them through libpq or pgx. lazysql and dblab get them from `lib/pq` without documentation. If dovetail uses pgx or `lib/pq`, it gets the same behaviour unless it turns it off.
- **XDG config dir.** sqlit, lazysql, Harlequin, pgcli, usql, rainfrog and dblab honour `$XDG_CONFIG_HOME`. Most also have a `*_CONFIG` override variable.
- **Saved file without passwords.** sqlit and dblab store connection data apart from secrets. The others mostly allow plain text in the file.
- **`password_command` exists in two tools.** sqlit (30 s timeout, any non-zero exit fails) and usql (10 s timeout, URL parts on stdin, global default, failure means no password). Both run it through the shell.
- **Keyring is the default where a tool saves secrets.** sqlit, pgcli, rainfrog and dblab use it. sqlit and rainfrog fall back to session-only memory when no keyring exists.
- **Prompt behaviour.** pgcli and usql have `-W` (force prompt) and `-w` (never prompt). pgcli connects first and prompts only on an auth error.
- **Env interpolation in config.** lazysql (`${env:VAR}`) and Harlequin (`${VAR}`, `${VAR:-default}`) let a config file name a variable in place of a secret.
- **Read-only is a common flag.** lazysql, Harlequin, dblab and usql (per transaction) offer it. Harlequin refuses to start if the adapter cannot enforce it.

### What users will expect

- `dovetail postgres://...`, `dovetail ./app.db` and `DATABASE_URL=... dovetail` all work.
- `PGHOST`, `PGUSER`, `PGPASSWORD`, `PGSERVICE` and `~/.pgpass` work as in psql.
- The config path follows `$XDG_CONFIG_HOME`.
- A way to run with no prompt in scripts, and a way to force one.

### Gaps and risks in the proposal

1. **Precedence with `PG*` variables is not stated.** pgx and `lib/pq` fill missing URL parts from `PG*` variables and read `.pgpass` on their own. `PGPASSWORD` wins over `.pgpass`. A password that dovetail sets itself (from a command or a prompt) wins over both. Decide and document one order. One option: URL password, then `password_command`, then driver defaults (`PGPASSWORD`, `.pgpass`), then prompt.
2. **Passwords can leak into the saved file.** A user can paste a URL with a password into the picker form. sqlit strips it before it writes ([config.py](https://github.com/Maxteabag/sqlit/blob/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f/sqlit/domains/connections/domain/config.py#L354)). dovetail must strip it too, or refuse it, and tell the user.
3. **Prompt on every start.** Without a keyring, a user with no `.pgpass` and no command types the password each run. sqlit and rainfrog keep it in memory for the session only. That matches the proposal, but say so in the docs.
4. **`password_command` contract.** Define the timeout, the trim rule (usql takes the first line; sqlit strips stdout), the failure path (error or prompt) and whether stdin carries the connection parts. Running a shell string from config is code execution. Keep it in the user's own config file only. Do not read it from a project-local file, as lazysql and Harlequin read project files.
5. **`DATABASE_URL` may point at another engine.** In many projects it holds a MySQL or other URL. dovetail should give a clear error for an unsupported scheme.
6. **`.env` files.** rainfrog reads `DATABASE_URL` from `.env`. The proposal does not. Users of rainfrog may expect it.
7. **No `-w` / `-W` style flags.** The proposal has no flag to forbid or force a prompt. Scripts and CI need the first.
8. **TLS and other URL parameters.** A picker form with only host, port, user and database loses `sslmode`, `sslrootcert` and similar. lazysql and sqlit let a saved entry hold a full URL. Allow a URL field or a params field.
9. **Read-only enforcement.** dovetail is read-only by design. Users connect it to production. Enforce it at the session level (for Postgres, `default_transaction_read_only`; for SQLite, open with `mode=ro`), as dblab and Harlequin do.
10. **File permissions.** The saved file holds host and user names. sqlit writes its secret file with mode 0600. Do the same for `connections.json`. Note that libpq ignores a `.pgpass` that is group- or world-readable ([libpq docs](https://www.postgresql.org/docs/current/libpq-pgpass.html)); show that reason if a lookup fails.
11. **Out of scope today, but common.** SSH tunnels (sqlit, pgcli, dblab, lazysql `Commands`), Docker discovery (sqlit) and Kubernetes forwards (usql). Users can run `ssh -L` by hand.

## Sources

Repositories (permalinked commit):

- sqlit: https://github.com/Maxteabag/sqlit/tree/e1d3a3f6623cb4f174eb2dd0feca69b4a8452e8f
- lazysql: https://github.com/jorgerojas26/lazysql/tree/7be64b201175d8e9490bc7b4d0d7ffb5df1dbc9f
- Harlequin: https://github.com/tconbeer/harlequin/tree/96c2b011247b1a9a011b21c3cb7afe9e358353e5
- Harlequin docs source: https://github.com/tconbeer/harlequin-web/tree/f61c3504695394f7e2d0f5afd61203ab2c936b2d/src/docs
- gobang: https://github.com/TaKO8Ki/gobang/tree/7b1b5f7eba3ea98a5d254a12ea31f383ee7737d1
- pgcli: https://github.com/dbcli/pgcli/tree/8b3b281fc692f5732a262b3aa95d57add8fea438
- usql: https://github.com/xo/usql/tree/430c93f0a2c77d76992b080c1ef973ce7e263256
- rainfrog: https://github.com/achristmascarl/rainfrog/tree/aea83ec9eb29bbd56482a03cbf3180e72d3950bb
- dblab: https://github.com/danvergara/dblab/tree/2f3ca21e72f0460820abda7a21b6183ddeb6d295

Docs:

- Harlequin config discovery: https://harlequin.sh/docs/config-file/discovery
- Harlequin config schema: https://harlequin.sh/docs/config-file/creating-config
- Harlequin profiles: https://harlequin.sh/docs/config-file/profiles
- Harlequin Postgres adapter: https://harlequin.sh/docs/postgres/index
- libpq password file: https://www.postgresql.org/docs/current/libpq-pgpass.html
- libpq environment variables: https://www.postgresql.org/docs/current/libpq-envars.html

Drivers:

- pgx `pgconn/config.go` (v5.13.0): https://github.com/jackc/pgx/blob/v5.13.0/pgconn/config.go
- lib/pq `conn.go` (v1.10.9): https://github.com/lib/pq/blob/v1.10.9/conn.go
- lib/pq `connector.go` (v1.10.9): https://github.com/lib/pq/blob/v1.10.9/connector.go
