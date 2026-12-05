// Package sqlite reads the catalog of an SQLite file.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/awalvie/dovetail/internal/schema"
	_ "modernc.org/sqlite"
)

// Reader reads the main database of an SQLite file, read-only.
type Reader struct{}

// Read opens the file read-only and reads its tables and columns.
func (Reader) Read(ctx context.Context, path string) (*schema.Schema, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	dsn := (&url.URL{
		Scheme:   "file",
		Opaque:   (&url.URL{Path: path}).EscapedPath(),
		RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)",
	}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	names, err := tableNames(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("read tables of %s: %w", path, err)
	}
	s := schema.New()
	for _, name := range names {
		t := &schema.Table{ID: schema.TableID("main." + name), Name: name}
		if t.Columns, err = columns(ctx, db, name); err != nil {
			return nil, fmt.Errorf("read columns of %s: %w", name, err)
		}
		s.Tables[t.ID] = t
	}
	return s, nil
}

// tableNames lists tables and views in the main database. It hides
// sqlite_ internal tables and the shadow tables of virtual tables.
func tableNames(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name FROM pragma_table_list
		WHERE schema = 'main' AND type IN ('table', 'view')
		  AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// columns lists the columns of a table in table order. It includes
// generated columns and leaves out the hidden columns of virtual tables.
func columns(ctx context.Context, db *sql.DB, table string) ([]schema.Column, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name, type, "notnull", pk FROM pragma_table_xinfo(?)
		WHERE hidden IN (0, 2, 3) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []schema.Column
	pkCount := 0
	for rows.Next() {
		var c schema.Column
		var notNull int
		if err := rows.Scan(&c.Name, &c.Type, &notNull, &c.PKPos); err != nil {
			return nil, err
		}
		c.Nullable = notNull == 0
		if c.PKPos > 0 {
			pkCount++
		}
		cols = append(cols, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// A lone INTEGER PRIMARY KEY is the rowid and cannot hold NULL,
	// although SQLite reports "notnull" as declared.
	if pkCount == 1 {
		for i := range cols {
			if cols[i].PKPos > 0 && strings.EqualFold(cols[i].Type, "integer") {
				cols[i].Nullable = false
			}
		}
	}
	return cols, nil
}
