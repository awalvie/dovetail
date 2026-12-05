# Dovetail stores no passwords and does not use the OS keyring

Saved connections in `~/.config/dovetail/connections.json` never hold a password; dovetail strips it from a pasted URL before it saves. Passwords come from the driver's own sources (`PGPASSWORD`, `~/.pgpass`), from a `password_command` in the user's own config, or from a prompt. Tools such as sqlit and pgcli use the OS keyring instead; we chose not to, to avoid a platform-specific dependency and to keep every secret in tools the user already trusts. See `docs/research/connection-credentials.md`.
