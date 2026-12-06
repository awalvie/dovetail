package conn

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// demoSQL builds the demo database. It is a copy of testdata/complex_sqlite.sql;
// a test keeps the two equal.
//
//go:embed demo.sql
var demoSQL string

// Demo builds the built-in sample database in a temporary SQLite file.
// Call cleanup when done. It needs no network and no other database.
func Demo() (c Connection, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "dovetail-demo-")
	if err != nil {
		return Connection{}, nil, err
	}
	cleanup = func() { os.RemoveAll(dir) }
	path := filepath.Join(dir, "demo.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		cleanup()
		return Connection{}, nil, err
	}
	defer db.Close()
	if _, err := db.Exec(demoSQL); err != nil {
		cleanup()
		return Connection{}, nil, fmt.Errorf("build demo database: %w", err)
	}
	return Connection{Kind: SQLite, Addr: path, Display: "demo"}, cleanup, nil
}
