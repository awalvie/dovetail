package cli_test

import (
	"context"
	"errors"
	"testing"

	"github.com/awalvie/dovetail/internal/cli"
	"github.com/awalvie/dovetail/internal/conn"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
)

func noSource(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestRootOpensPickerWithoutSource(t *testing.T) {
	noSource(t)
	db := fixture.SQLite(t, "complex_sqlite.sql")
	var s *schema.Schema
	var title string
	defer cli.StubPicker(true, func(load tui.LoadFunc) error {
		saved, err := conn.AddSaved(conn.Saved{Name: "x", URL: db})
		if err != nil {
			return err
		}
		s, title, err = load(context.Background(), saved, "")
		return err
	})()
	if _, err := run(t); err != nil {
		t.Fatal(err)
	}
	if s == nil || len(s.Tables) == 0 || title != db {
		t.Fatalf("loader gave %v, %q", s, title)
	}
}

func TestRootNoSourceNoTerminal(t *testing.T) {
	noSource(t)
	defer cli.StubPicker(false, func(tui.LoadFunc) error {
		t.Error("the picker opened without a terminal")
		return nil
	})()
	_, err := run(t)
	if !errors.Is(err, conn.ErrNoSource) {
		t.Fatalf("want the usage error, got %v", err)
	}
}

func TestRootArgumentSkipsPicker(t *testing.T) {
	noSource(t)
	db := fixture.SQLite(t, "complex_sqlite.sql")
	defer cli.StubPicker(true, func(tui.LoadFunc) error {
		t.Error("the picker opened with an argument")
		return nil
	})()
	openTUI(t, db)
}
