package cli_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/cli"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/golden"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// openTUI runs the root command with args, and returns the screen that
// the TUI would draw at 120x40 for what the command loaded.
func openTUI(t *testing.T, args ...string) (screen, title string) {
	t.Helper()
	called := false
	defer cli.StubTUI(func(s *schema.Schema, ttl string) error {
		called = true
		title = ttl
		var m tea.Model = tui.New(s, tui.Options{Title: "db", Profile: colorprofile.ANSI})
		m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		screen = ansi.Strip(m.View().Content) + "\n"
		return nil
	})()
	if _, err := run(t, args...); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("the TUI did not open")
	}
	return screen, title
}

func TestRootOpensTUISQLite(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	screen, title := openTUI(t, db)
	if title != db {
		t.Fatalf("title %q, want %q", title, db)
	}
	if !strings.Contains(screen, "users") {
		t.Fatalf("screen lacks the users table:\n%s", screen)
	}
}

func TestRootOpensTUIPostgres(t *testing.T) {
	eachPostgres(t, func(t *testing.T, pg *fixture.Postgres) {
		screen, _ := openTUI(t, pg.URL)
		golden.Assert(t, "tui_pg_120x40", screen)
	})
}

func TestRootOpensTUIDemo(t *testing.T) {
	screen, _ := openTUI(t, "--demo")
	if !strings.Contains(screen, "Tables") {
		t.Fatalf("no table list:\n%s", screen)
	}
}

func TestRootBadFile(t *testing.T) {
	defer cli.StubTUI(func(*schema.Schema, string) error {
		t.Error("the TUI opened on a bad file")
		return nil
	})()
	if _, err := run(t, "/nonexistent/x.db"); err == nil {
		t.Fatal("want error")
	}
}
