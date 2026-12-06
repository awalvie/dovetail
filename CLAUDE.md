# Dovetail

Dovetail shows the schema of a live database as a diagram in the terminal (Go).

## Commands

- Dev shell: `nix develop` (Go, PostgreSQL, sqlite3, govulncheck, goreleaser)
- Test: `nix develop -c go test ./...`
- TUI: `internal/tui` (Bubble Tea v2). Tests send messages and compare `View()` with golden files in `internal/tui/testdata/golden`
- Update golden files: `nix develop -c go test ./internal/tui ./internal/diagram -update`, then review the diff
- Diagram layout: `internal/diagram` (pure `Layout`, tested with golden files) on the grid in `internal/glyph`
- Canvas: `internal/canvas` (layout with `nulab/autog`, edge routing, spatial moves); `internal/tui/canvas.go` holds pan and jump
- Release check: `nix develop -c goreleaser check` and `nix develop -c goreleaser release --snapshot --clean`. A tag `v*` runs `.github/workflows/release.yml`
- Nix package: `nix build`. After a `go.mod` change, update `vendorHash` in `flake.nix`
- Vulnerability scan: `nix develop -c govulncheck ./...`

## Conventions

- `internal/schema`: database-neutral model, tables keyed by catalog id. Holds kinds, indexes, foreign keys (ordered column pairs, rules, flags) and row estimates.
- `internal/catalog`: `Reader` interface (connection to schema model); one sub-package per database.
- `internal/render`: text output. `internal/cli`: Cobra commands. `cmd/dovetail`: main, wraps the root command with `fang`.
- `internal/catalog/postgres`: reads `pg_catalog` in bulk (pgx v5). The URL scheme picks the reader in `internal/cli/show.go`.
- `internal/golden`, `internal/fixture`: test helpers (`fixture.StartPostgres` runs a temp server). Tests check CLI output against golden files.

## Gotchas

## Rules

- Commit only when asked.
- Use Conventional Commits: `type(scope): summary`.
- After a change, update the docs it touches. Leave other sections alone.

## Writing

For docs, comments, commit messages and replies:

- Use ASD-STE100 Simplified Technical English (the `simple-english` skill).
- Use Orwell's rules: cut every word you can, use the short plain word, use the active voice, no jargon or stock phrases when an everyday word works.

## Agent skills

### Issue tracker

Issues live in GitHub Issues for this repo, through the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The tracker uses the five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
