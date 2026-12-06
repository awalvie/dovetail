// Package sqlite reads the catalog of an SQLite file.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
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

	infos, err := tableInfos(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("read tables of %s: %w", path, err)
	}
	stats, err := rowStats(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("read statistics of %s: %w", path, err)
	}
	s := schema.New()
	s.Dialect = schema.SQLite
	byName := map[string]*schema.Table{} // lower-case name
	for _, info := range infos {
		t := &schema.Table{ID: schema.TableID("main." + info.name), Name: info.name, Kind: info.kind}
		if t.Columns, err = columns(ctx, db, info.name); err != nil {
			return nil, fmt.Errorf("read columns of %s: %w", info.name, err)
		}
		if t.Indexes, err = indexes(ctx, db, info.name, t.Columns); err != nil {
			return nil, fmt.Errorf("read indexes of %s: %w", info.name, err)
		}
		if n, ok := stats[info.name]; ok {
			t.Rows = schema.RowEstimate{Count: n, Known: true}
		}
		s.Tables[t.ID] = t
		byName[strings.ToLower(info.name)] = t
	}
	// Keys need every table, so they come in a second pass.
	for _, t := range s.Tables {
		if t.Kind != schema.KindTable {
			continue
		}
		if t.ForeignKeys, err = foreignKeys(ctx, db, t.Name, byName); err != nil {
			return nil, fmt.Errorf("read foreign keys of %s: %w", t.Name, err)
		}
		for i := range t.ForeignKeys {
			fk := &t.ForeignKeys[i]
			fk.OneToOne = !fk.Broken && t.HasUniqueOn(fk.ChildColumns())
		}
	}
	return s, nil
}

type tableInfo struct {
	name string
	kind schema.Kind
}

// tableInfos lists tables and views in the main database. It hides
// sqlite_ internal tables and the shadow tables of virtual tables.
func tableInfos(ctx context.Context, db *sql.DB) ([]tableInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name, type FROM pragma_table_list
		WHERE schema = 'main' AND type IN ('table', 'view')
		  AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var infos []tableInfo
	for rows.Next() {
		var n, typ string
		if err := rows.Scan(&n, &typ); err != nil {
			return nil, err
		}
		kind := schema.KindTable
		if typ == "view" {
			kind = schema.KindView
		}
		infos = append(infos, tableInfo{n, kind})
	}
	return infos, rows.Err()
}

// rowStats reads row counts from sqlite_stat1. It never counts rows.
// Tables without statistics are missing from the result.
func rowStats(ctx context.Context, db *sql.DB) (map[string]int64, error) {
	stats := map[string]int64{}
	var n int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'sqlite_stat1'`).Scan(&n)
	if err != nil || n == 0 {
		return stats, err
	}
	rows, err := db.QueryContext(ctx, `SELECT tbl, stat FROM sqlite_stat1 ORDER BY tbl, idx IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tbl, stat string
		if err := rows.Scan(&tbl, &stat); err != nil {
			return nil, err
		}
		if _, seen := stats[tbl]; seen {
			continue
		}
		// The first number of every stat is the row count of the table.
		first, _, _ := strings.Cut(stat, " ")
		if count, err := strconv.ParseInt(first, 10, 64); err == nil {
			stats[tbl] = count
		}
	}
	return stats, rows.Err()
}

// indexes lists the primary key first, then the other indexes.
func indexes(ctx context.Context, db *sql.DB, table string, cols []schema.Column) ([]schema.Index, error) {
	var ixs []schema.Index
	var pk []schema.Column
	for _, c := range cols {
		if c.PKPos > 0 {
			pk = append(pk, c)
		}
	}
	sort.Slice(pk, func(a, b int) bool { return pk[a].PKPos < pk[b].PKPos })
	if len(pk) > 0 {
		ix := schema.Index{Name: "PRIMARY KEY", Unique: true, Primary: true}
		for _, c := range pk {
			ix.Columns = append(ix.Columns, c.Name)
		}
		ixs = append(ixs, ix)
	}
	rows, err := db.QueryContext(ctx,
		`SELECT name, "unique", origin, partial FROM pragma_index_list(?) ORDER BY seq`, table)
	if err != nil {
		return nil, err
	}
	var found []schema.Index
	for rows.Next() {
		var ix schema.Index
		var unique, partial int
		var origin string
		if err := rows.Scan(&ix.Name, &unique, &origin, &partial); err != nil {
			rows.Close()
			return nil, err
		}
		if origin == "pk" {
			continue // the primary key is built above
		}
		ix.Unique, ix.Partial = unique == 1, partial == 1
		found = append(found, ix)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for _, ix := range found {
		kr, err := db.QueryContext(ctx,
			`SELECT cid, name FROM pragma_index_xinfo(?) WHERE key = 1 ORDER BY seqno`, ix.Name)
		if err != nil {
			return nil, err
		}
		for kr.Next() {
			var cid int
			var name sql.NullString
			if err := kr.Scan(&cid, &name); err != nil {
				kr.Close()
				return nil, err
			}
			if cid == -2 { // expression key
				ix.Expression = true
			}
			ix.Columns = append(ix.Columns, name.String)
		}
		err = kr.Err()
		kr.Close()
		if err != nil {
			return nil, err
		}
		ixs = append(ixs, ix)
	}
	return ixs, nil
}

// foreignKeys reads the keys that leave a table. SQLite numbers keys in
// reverse order of declaration, so the query sorts by id descending.
func foreignKeys(ctx context.Context, db *sql.DB, table string, byName map[string]*schema.Table) ([]schema.ForeignKey, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, "table", "from", "to", on_update, on_delete
		FROM pragma_foreign_key_list(?) ORDER BY id DESC, seq`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var fks []schema.ForeignKey
	lastID := -1
	var toNull []bool
	for rows.Next() {
		var id int
		var parent, from, onUpdate, onDelete string
		var to sql.NullString
		if err := rows.Scan(&id, &parent, &from, &to, &onUpdate, &onDelete); err != nil {
			return nil, err
		}
		if id != lastID {
			lastID = id
			fks = append(fks, schema.ForeignKey{
				ParentName: parent,
				OnDelete:   rule(onDelete),
				OnUpdate:   rule(onUpdate),
				Validated:  true,
				Enforced:   true,
			})
			toNull = append(toNull, !to.Valid)
		}
		fk := &fks[len(fks)-1]
		fk.Pairs = append(fk.Pairs, schema.ColumnPair{Child: from, Parent: to.String})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range fks {
		fk := &fks[i]
		p, ok := byName[strings.ToLower(fk.ParentName)]
		if !ok || p.Kind != schema.KindTable {
			fk.Broken = true
			continue
		}
		fk.Parent = p.ID
		fk.ParentName = p.Name
		if toNull[i] { // no parent column named: use the parent primary key
			pk := p.PrimaryKey()
			if len(pk) != len(fk.Pairs) {
				fk.Broken = true
				continue
			}
			for j := range fk.Pairs {
				fk.Pairs[j].Parent = pk[j]
			}
		}
		if !p.HasUniqueOn(fk.ParentColumns()) {
			fk.Broken = true
		}
	}
	return fks, nil
}

func rule(s string) schema.Rule {
	switch strings.ToUpper(s) {
	case "RESTRICT":
		return schema.Restrict
	case "CASCADE":
		return schema.Cascade
	case "SET NULL":
		return schema.SetNull
	case "SET DEFAULT":
		return schema.SetDefault
	}
	return schema.NoAction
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
