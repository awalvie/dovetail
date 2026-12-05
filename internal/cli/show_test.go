package cli_test

import (
	"bytes"
	"testing"

	"github.com/awalvie/dovetail/internal/cli"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/golden"
)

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
