package cli_test

import (
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/golden"
)

func TestImpact(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	for _, table := range []string{
		"users",             // cascades, SET NULL, may block; cycle with teams
		"orders",            // nested cascades and blocks
		"teams",             // other side of the users cycle
		"comments",          // self-referencing cascade
		"order_items",       // composite key
		"schema_migrations", // isolated
	} {
		t.Run(table, func(t *testing.T) {
			out, err := run(t, "impact", table, db)
			if err != nil {
				t.Fatal(err)
			}
			golden.Assert(t, "impact_"+table, out)
		})
	}
}

func TestImpactEdgeCases(t *testing.T) {
	db := fixture.SQLite(t, "edge_sqlite.sql")
	for _, table := range []string{
		"cycle_a", // cascade cycle, two paths to one table
		"parent",  // SET DEFAULT
	} {
		t.Run(table, func(t *testing.T) {
			out, err := run(t, "impact", table, db)
			if err != nil {
				t.Fatal(err)
			}
			golden.Assert(t, "impact_edge_"+table, out)
		})
	}
}

func TestImpactErrors(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	if _, err := run(t, "impact", "nope", db); err == nil {
		t.Fatal("want error for unknown table")
	}
	_, err := run(t, "impact", "seller_revenue", db)
	if err == nil || !strings.Contains(err.Error(), "no rows") {
		t.Fatalf("want view error, got %v", err)
	}
}

func TestImpactDemo(t *testing.T) {
	out, err := run(t, "impact", "--demo", "users")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "Delete impact of users") {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestImpactPostgres(t *testing.T) {
	requirePostgres(t)
	for _, table := range []string{
		"users",            // hub: cascades, SET NULL, NO ACTION, RESTRICT
		"orders",           // nested
		"comments",         // self cascade
		"ticket_queues",    // SET DEFAULT
		"tickets",          // delete trigger on the root
		"teams_archive",    // NOT VALID key
		"tenant_tickets",   // column-list SET NULL
		"audit.events",     // FK from a table to a partitioned table
		"billing.settings", // same name in two schemas
		"vehicles",         // INHERITS parent
	} {
		t.Run(table, func(t *testing.T) {
			out, err := run(t, "impact", table, pgURL)
			if err != nil {
				t.Fatal(err)
			}
			golden.Assert(t, "impact_pg_"+table, out)
		})
	}
}
