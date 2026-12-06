package cli_test

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/cli"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/golden"
)

// pgServers are the throwaway PostgreSQL servers of this test run, one per
// version found. It is empty when the PostgreSQL tools are not found.
var pgServers []*fixture.Postgres

func TestMain(m *testing.M) {
	code := 1
	func() {
		for _, bin := range fixture.PostgresBins() {
			pg, err := fixture.StartPostgres(bin, "complex.sql")
			if err != nil {
				fmt.Fprintln(os.Stderr, "start postgres:", err)
				return
			}
			defer pg.Stop()
			pgServers = append(pgServers, pg)
		}
		code = m.Run()
	}()
	os.Exit(code)
}

// eachPostgres runs f against every PostgreSQL version in pgServers, as
// subtests. All versions must give the same output, so they share the
// golden files. It skips the test when there is no server.
func eachPostgres(t *testing.T, f func(t *testing.T, pg *fixture.Postgres)) {
	t.Helper()
	if len(pgServers) == 0 {
		t.Skip("initdb is not on PATH; run inside nix develop")
	}
	for _, pg := range pgServers {
		t.Run(fmt.Sprintf("pg%d", pg.Major), func(t *testing.T) { f(t, pg) })
	}
}

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := cli.NewRootCmd("test")
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestShow(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	for _, table := range []string{"users", "order_items", "products", "LegacyImport"} {
		t.Run(table, func(t *testing.T) {
			out, err := run(t, "show", table, db)
			if err != nil {
				t.Fatal(err)
			}
			golden.Assert(t, "show_"+table, out)
		})
	}
}

func TestShowUnknownTable(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	out, err := run(t, "show", "nope", db)
	if err == nil {
		t.Fatalf("want error, got output %q", out)
	}
	golden.Assert(t, "show_unknown", err.Error()+"\n")
}

func TestShowMissingFile(t *testing.T) {
	_, err := run(t, "show", "users", "/nonexistent/x.db")
	if err == nil {
		t.Fatal("want error")
	}
}

func showGolden(t *testing.T, fixtureName, prefix string, tables ...string) {
	t.Helper()
	db := fixture.SQLite(t, fixtureName)
	for _, table := range tables {
		t.Run(table, func(t *testing.T) {
			out, err := run(t, "show", table, db)
			if err != nil {
				t.Fatal(err)
			}
			golden.Assert(t, prefix+table, out)
		})
	}
}

func TestShowRelations(t *testing.T) {
	showGolden(t, "complex_sqlite.sql", "show_",
		"shipment_items",    // composite FK
		"order_items",       // composite FK seen from the parent
		"employees",         // self reference
		"user_profiles",     // one-to-one
		"invoices",          // one-to-one
		"schema_migrations", // isolated table
		"seller_revenue",    // view
		"users",             // known row estimate
	)
}

func TestShowEdgeCases(t *testing.T) {
	showGolden(t, "edge_sqlite.sql", "edge_",
		"parent", "ghost_child", "loose_child", "implicit_child",
		"one_full", "one_partial", "one_expr")
}

func TestShowHidesInternalTables(t *testing.T) {
	edge := fixture.SQLite(t, "edge_sqlite.sql")
	if out, err := run(t, "show", "docs_data", edge); err == nil {
		t.Fatalf("shadow table must be hidden, got %q", out)
	}
	full := fixture.SQLite(t, "complex_sqlite.sql")
	if out, err := run(t, "show", "sqlite_sequence", full); err == nil {
		t.Fatalf("sqlite_sequence must be hidden, got %q", out)
	}
}

func TestShowPostgres(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		for _, table := range []string{
			"users",             // hub; known estimate
			"products",          // generated column, checks, partial index
			"shipment_items",    // composite FK
			"order_items",       // composite FK seen from the parent
			"employees",         // self reference
			"user_profiles",     // one-to-one
			"schema_migrations", // isolated
			"seller_revenue",    // view
			"product_ratings",   // materialized view
			"tickets",           // SET DEFAULT, RESTRICT, NOT VALID, delete trigger, partial unique
			"ticket_queues",     // SET DEFAULT seen from the parent
			"vehicles",          // INHERITS parent
			"cars",              // INHERITS child
			"audit.events",      // partitioned: folds partitions, sums rows
			"event_notes",       // FK to a partitioned table
			"billing.settings",  // same name in two schemas
			"invoices",          // other schema, enum column
			"LegacyImport",      // mixed-case names
		} {
			t.Run(table, func(t *testing.T) {
				out, err := run(t, "show", table, pg.URL)
				if err != nil {
					t.Fatal(err)
				}
				golden.Assert(t, "pg_"+table, out)
			})
		}
	})
}

func TestShowPostgresHidesInternals(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		for _, table := range []string{"events_2026", "pg_class", "pg_toast"} {
			if out, err := run(t, "show", table, pg.URL); err == nil {
				t.Fatalf("%s must be hidden, got %q", table, out)
			}
		}
	})
}

func TestShowPostgresAmbiguousName(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		_, err := run(t, "show", "settings", pg.URL)
		if err == nil {
			t.Fatal("want error")
		}
		golden.Assert(t, "pg_ambiguous", err.Error()+"\n")
	})
}

func TestVersion(t *testing.T) {
	out, err := run(t, "--version")
	if err != nil {
		t.Fatal(err)
	}
	golden.Assert(t, "version", out)
}

func TestHelp(t *testing.T) {
	out, err := run(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	golden.Assert(t, "help", out)
}

func TestTableNameMatching(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	if _, err := run(t, "show", "Users", db); err != nil {
		t.Fatalf("case-folded name: %v", err)
	}
	if _, err := run(t, "show", "legacyimport", db); err != nil {
		t.Fatalf("case-folded name: %v", err)
	}
}

func TestNameErrors(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	var sb strings.Builder
	for _, args := range [][]string{
		{"show", "ordrs", db},
		{"impact", "usrs", db},
		{"show", "zzzzzz", db},
		{"show", "--demo"},
		{"impact", "--demo"},
		{"show", "a", "b", "c"},
		{"impact", "a", "b", "c"},
		{"export", "--mermaid", "a", "b"},
		{"a", "b"},
	} {
		_, err := run(t, args...)
		if err == nil {
			t.Fatalf("%v: want error", args)
		}
		sb.WriteString(strings.Join(args[:min(2, len(args))], " ") + ": " + err.Error() + "\n")
	}
	golden.Assert(t, "name_errors", sb.String())
}
