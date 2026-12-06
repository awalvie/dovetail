package cli_test

import (
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/golden"
)

func TestExportMermaidSQLite(t *testing.T) {
	for _, name := range []string{"complex", "edge"} {
		t.Run(name, func(t *testing.T) {
			db := fixture.SQLite(t, name+"_sqlite.sql")
			out, err := run(t, "export", "--mermaid", db)
			if err != nil {
				t.Fatal(err)
			}
			golden.Assert(t, "mermaid_sqlite_"+name, out)
		})
	}
}

func TestExportMermaidPostgres(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		out, err := run(t, "export", "--mermaid", pg.URL)
		if err != nil {
			t.Fatal(err)
		}
		golden.Assert(t, "mermaid_pg_complex", out)
	})
}

func TestExportNeedsFormat(t *testing.T) {
	if _, err := run(t, "export", "--demo"); err == nil {
		t.Fatal("want error without a format")
	}
}

func TestDemo(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "")
	out, err := run(t, "export", "--mermaid", "--demo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "erDiagram\n") || !strings.Contains(out, "users {") {
		t.Fatalf("unexpected demo output: %.200s", out)
	}
	if _, err := run(t, "--demo", "show", "users"); err != nil {
		t.Fatal(err)
	}
}

func TestDemoRejectsArgument(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	if _, err := run(t, "show", "users", db, "--demo"); err == nil {
		t.Fatal("want error")
	}
}
