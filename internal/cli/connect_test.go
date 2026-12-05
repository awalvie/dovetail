package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/fixture"
)

func TestShowFromEnv(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", db)
	if _, err := run(t, "show", "users"); err != nil {
		t.Fatal(err)
	}
}

func TestShowFromDotEnv(t *testing.T) {
	db := fixture.SQLite(t, "complex_sqlite.sql")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL="+db+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("DATABASE_URL", "")
	if _, err := run(t, "show", "users"); err != nil {
		t.Fatal(err)
	}
}

func TestShowNoConnection(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "")
	_, err := run(t, "show", "users")
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("want usage error, got %v", err)
	}
}

func TestShowErrorHidesPassword(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "")
	_, err := run(t, "show", "users", "-w", "postgres://bob:s3cret@db.invalid/app?sslpassword=k2")
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "k2") {
		t.Fatalf("error leaks: %v", err)
	}
}
