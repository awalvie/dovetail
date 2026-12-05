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
