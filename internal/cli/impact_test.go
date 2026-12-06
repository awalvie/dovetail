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
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		for _, table := range []string{
			"users",            // hub: cascades, SET NULL, NO ACTION, RESTRICT
			"orders",           // nested
			"comments",         // self cascade
			"ticket_queues",    // SET DEFAULT
			"tickets",          // delete trigger on the root
			"teams_archive",    // NOT VALID key
			"audit.events",     // FK from a table to a partitioned table
			"billing.settings", // same name in two schemas
			"vehicles",         // INHERITS parent
		} {
			t.Run(table, func(t *testing.T) {
				out, err := run(t, "impact", table, pg.URL)
				if err != nil {
					t.Fatal(err)
				}
				golden.Assert(t, "impact_pg_"+table, out)
			})
		}
	})
}

// A NOT ENFORCED key (PostgreSQL 18) runs no ON DELETE rule, so the
// delete impact skips it.
func TestImpactPostgresNotEnforced(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		if pg.Extra(18) == "" {
			t.Skipf("PostgreSQL %d has no NOT ENFORCED keys", pg.Major)
		}
		out, err := run(t, "impact", "warehouses", pg.Extra(18))
		if err != nil {
			t.Fatal(err)
		}
		golden.Assert(t, "impact_pg18_warehouses", out)
	})
}

// Column-list SET NULL needs PostgreSQL 15.
func TestShowImpactPostgresColumnListSetNull(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		url := pg.Extra(15)
		if url == "" {
			t.Skipf("PostgreSQL %d has no column-list SET NULL", pg.Major)
		}
		out, err := run(t, "show", "tenant_replies", url)
		if err != nil {
			t.Fatal(err)
		}
		golden.Assert(t, "pg_tenant_replies", out)
		out, err = run(t, "impact", "tenant_tickets", url)
		if err != nil {
			t.Fatal(err)
		}
		golden.Assert(t, "impact_pg_tenant_tickets", out)
	})
}
