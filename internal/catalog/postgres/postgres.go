// Package postgres reads the catalog of a PostgreSQL database (14+).
// It reads pg_catalog only, in bulk: one query per catalog, all inside
// one read-only repeatable-read transaction. See ADR 0001.
package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/awalvie/dovetail/internal/schema"
	"github.com/jackc/pgx/v5"
)

// Reader reads one PostgreSQL database.
type Reader struct{}

// Read connects with a postgres:// URL (or a key=value string) and
// reads the catalog. It never writes and never reads table rows.
func (Reader) Read(ctx context.Context, connection string) (*schema.Schema, error) {
	cfg, err := pgx.ParseConfig(connection)
	if err != nil {
		return nil, fmt.Errorf("parse connection: %w", err)
	}
	// Pin the session. An empty search_path keeps names exact: every
	// query below qualifies what it uses.
	set := map[string]string{
		"application_name":                    "dovetail",
		"search_path":                         "pg_catalog",
		"lock_timeout":                        "5s",
		"statement_timeout":                   "30s",
		"idle_in_transaction_session_timeout": "60s",
		"default_transaction_read_only":       "on",
	}
	for k, v := range set {
		cfg.RuntimeParams[k] = v
	}
	cfg.ConnectTimeout = 10 * time.Second
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close(context.Background())

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.Background())
	s, err := read(ctx, tx)
	if err != nil {
		return nil, err
	}
	return s, nil
}

type oid = uint32

// rel is one row of pg_class that dovetail cares about.
type rel struct {
	oid       oid
	schema    string
	name      string
	kind      string // r, p, v, m
	partition bool
	parent    oid // for a partition: the partitioned table
	tuples    float32
	table     *schema.Table
}

// relFilter picks the relations to read: no system schemas, no
// extension-owned objects. It needs c = pg_class and n = pg_namespace.
const relFilter = `
	c.relkind IN ('r', 'p', 'v', 'm')
	AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
	AND n.nspname NOT LIKE 'pg\_temp\_%'
	AND n.nspname NOT LIKE 'pg\_toast\_temp\_%'
	AND NOT EXISTS (
		SELECT 1 FROM pg_catalog.pg_depend d
		WHERE d.classid = 'pg_catalog.pg_class'::regclass
		  AND d.objid = c.oid AND d.deptype = 'e')`

func read(ctx context.Context, tx pgx.Tx) (*schema.Schema, error) {
	var version int
	var vs string
	if err := tx.QueryRow(ctx, `SHOW server_version_num`).Scan(&vs); err != nil {
		return nil, fmt.Errorf("read server version: %w", err)
	}
	version, _ = strconv.Atoi(vs)
	if version < 140000 {
		return nil, fmt.Errorf("PostgreSQL %d is too old; dovetail needs 14 or newer", version/10000)
	}

	rels, err := relations(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("read relations: %w", err)
	}
	byOID := map[oid]*rel{}
	for _, r := range rels {
		byOID[r.oid] = r
	}
	// root returns the relation a partition folds into.
	root := func(r *rel) *rel {
		for r.partition {
			p := byOID[r.parent]
			if p == nil {
				break
			}
			r = p
		}
		return r
	}

	s := schema.New()
	sums := map[oid]int64{}
	known := map[oid]bool{}
	for _, r := range rels {
		top := root(r)
		if top != r {
			// Folded partition: count it and add its rows to the root.
			if r.kind != "p" {
				top.table.Partitions++
			}
			if r.tuples >= 0 && r.kind != "p" {
				sums[top.oid] += int64(r.tuples)
				known[top.oid] = true
			}
		}
	}
	for _, r := range rels {
		if root(r) != r {
			continue
		}
		t := r.table
		if r.kind == "p" {
			t.Rows = schema.RowEstimate{Count: sums[r.oid], Known: known[r.oid]}
		}
		s.Tables[t.ID] = t
	}
	id := func(o oid) schema.TableID {
		if r := byOID[o]; r != nil {
			return root(r).table.ID
		}
		return ""
	}

	attnums, err := columns(ctx, tx, byOID)
	if err != nil {
		return nil, fmt.Errorf("read columns: %w", err)
	}
	if err := indexes(ctx, tx, byOID, attnums); err != nil {
		return nil, fmt.Errorf("read indexes: %w", err)
	}
	if err := constraints(ctx, tx, version, byOID, attnums, id); err != nil {
		return nil, fmt.Errorf("read constraints: %w", err)
	}
	if err := deleteTriggers(ctx, tx, byOID); err != nil {
		return nil, fmt.Errorf("read triggers: %w", err)
	}
	if s.Enums, err = enums(ctx, tx); err != nil {
		return nil, fmt.Errorf("read enums: %w", err)
	}
	for _, t := range s.Tables {
		for i := range t.ForeignKeys {
			fk := &t.ForeignKeys[i]
			fk.OneToOne = !fk.Broken && t.HasUniqueOn(fk.ChildColumns())
		}
	}
	return s, nil
}

func relations(ctx context.Context, tx pgx.Tx) ([]*rel, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.oid, n.nspname, c.relname, c.relkind::text, c.relispartition,
		       coalesce(i.inhparent, 0), c.reltuples
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_catalog.pg_inherits i ON i.inhrelid = c.oid AND c.relispartition
		WHERE `+relFilter+`
		ORDER BY n.nspname, c.relname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*rel
	for rows.Next() {
		r := &rel{}
		if err := rows.Scan(&r.oid, &r.schema, &r.name, &r.kind, &r.partition, &r.parent, &r.tuples); err != nil {
			return nil, err
		}
		kind := schema.KindTable
		switch r.kind {
		case "v":
			kind = schema.KindView
		case "m":
			kind = schema.KindMaterializedView
		case "p":
			kind = schema.KindPartitioned
		}
		t := &schema.Table{
			ID:     schema.TableID(strconv.FormatUint(uint64(r.oid), 10)),
			Schema: r.schema,
			Name:   r.name,
			Kind:   kind,
		}
		// reltuples is -1 when the table was never analysed (PG 14+).
		// A partitioned parent holds no rows itself: the caller sums.
		if r.kind != "p" && r.tuples >= 0 {
			t.Rows = schema.RowEstimate{Count: int64(r.tuples), Known: true}
		}
		r.table = t
		out = append(out, r)
	}
	return out, rows.Err()
}

// columns fills the columns. It returns the attnum to name map of each
// relation, which the other catalogs use.
func columns(ctx context.Context, tx pgx.Tx, byOID map[oid]*rel) (map[oid]map[int16]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.attrelid, a.attnum, a.attname, pg_catalog.format_type(a.atttypid, a.atttypmod),
		       a.attnotnull, a.attgenerated <> ''
		FROM pg_catalog.pg_attribute a
		JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE a.attnum > 0 AND NOT a.attisdropped AND `+relFilter+`
		ORDER BY a.attrelid, a.attnum`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[oid]map[int16]string{}
	for rows.Next() {
		var o oid
		var num int16
		var c schema.Column
		var notNull bool
		if err := rows.Scan(&o, &num, &c.Name, &c.Type, &notNull, &c.Generated); err != nil {
			return nil, err
		}
		c.Nullable = !notNull
		r := byOID[o]
		if r == nil {
			continue
		}
		if names[o] == nil {
			names[o] = map[int16]string{}
		}
		names[o][num] = c.Name
		// A partition has the columns of its parent: the parent shows them.
		if r.partition {
			continue
		}
		r.table.Columns = append(r.table.Columns, c)
	}
	return names, rows.Err()
}

func indexes(ctx context.Context, tx pgx.Tx, byOID map[oid]*rel, names map[oid]map[int16]string) error {
	rows, err := tx.Query(ctx, `
		SELECT i.indrelid, ic.relname, i.indkey::int2[], i.indnkeyatts,
		       i.indisunique, i.indisprimary, i.indpred IS NOT NULL
		FROM pg_catalog.pg_index i
		JOIN pg_catalog.pg_class ic ON ic.oid = i.indexrelid
		JOIN pg_catalog.pg_class c ON c.oid = i.indrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE i.indisvalid AND `+relFilter+`
		ORDER BY i.indrelid, ic.relname`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var o oid
		var ix schema.Index
		var key []int16
		var nkey int16
		if err := rows.Scan(&o, &ix.Name, &key, &nkey, &ix.Unique, &ix.Primary, &ix.Partial); err != nil {
			return err
		}
		r := byOID[o]
		if r == nil || r.partition || (r.kind != "r" && r.kind != "p") {
			continue
		}
		for _, num := range key[:nkey] {
			if num == 0 {
				ix.Expression = true
				ix.Columns = append(ix.Columns, "")
				continue
			}
			ix.Columns = append(ix.Columns, names[o][num])
		}
		if ix.Primary {
			for pos, name := range ix.Columns {
				for k := range r.table.Columns {
					if r.table.Columns[k].Name == name {
						r.table.Columns[k].PKPos = pos + 1
					}
				}
			}
			// The primary key goes first.
			r.table.Indexes = append([]schema.Index{ix}, r.table.Indexes...)
			continue
		}
		r.table.Indexes = append(r.table.Indexes, ix)
	}
	return rows.Err()
}

func constraints(ctx context.Context, tx pgx.Tx, version int, byOID map[oid]*rel,
	names map[oid]map[int16]string, id func(oid) schema.TableID) error {
	// Newer-only columns are read only when the server has them.
	delset, enforced := "NULL::int2[]", "true"
	if version >= 150000 {
		delset = "k.confdelsetcols"
	}
	if version >= 180000 {
		enforced = "k.conenforced"
	}
	rows, err := tx.Query(ctx, `
		SELECT k.conrelid, k.conname, k.contype::text, k.conkey::int2[], k.confkey::int2[],
		       k.confrelid, k.confdeltype::text, k.confupdtype::text,
		       k.convalidated, k.condeferrable, `+delset+`, `+enforced+`,
		       CASE WHEN k.contype = 'c' THEN pg_catalog.pg_get_constraintdef(k.oid) END
		FROM pg_catalog.pg_constraint k
		JOIN pg_catalog.pg_class c ON c.oid = k.conrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE k.contype IN ('f', 'c') AND k.conparentid = 0 AND `+relFilter+`
		ORDER BY k.conrelid, k.conname`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			o, ref          oid
			name, typ       string
			key, fkey, setc []int16
			del, upd        string
			valid, deferr   bool
			enf             bool
			def             *string
		)
		if err := rows.Scan(&o, &name, &typ, &key, &fkey, &ref, &del, &upd, &valid, &deferr, &setc, &enf, &def); err != nil {
			return err
		}
		r := byOID[o]
		if r == nil || r.partition {
			continue
		}
		if typ == "c" {
			if def != nil {
				expr := strings.TrimSpace(strings.TrimPrefix(*def, "CHECK"))
				r.table.Checks = append(r.table.Checks, schema.Check{Name: name, Expr: expr})
			}
			continue
		}
		fk := schema.ForeignKey{
			Name:       name,
			Parent:     id(ref),
			OnDelete:   rule(del),
			OnUpdate:   rule(upd),
			Deferrable: deferr,
			Validated:  valid,
			Enforced:   enf,
		}
		if p := byOID[ref]; p != nil {
			fk.ParentName = p.name
		}
		if fk.Parent == "" {
			fk.Broken = true
		}
		for i := range key {
			fk.Pairs = append(fk.Pairs, schema.ColumnPair{
				Child:  names[o][key[i]],
				Parent: names[ref][fkey[i]],
			})
		}
		for _, num := range setc {
			fk.SetColumns = append(fk.SetColumns, names[o][num])
		}
		r.table.ForeignKeys = append(r.table.ForeignKeys, fk)
	}
	return rows.Err()
}

func rule(c string) schema.Rule {
	switch c {
	case "r":
		return schema.Restrict
	case "c":
		return schema.Cascade
	case "n":
		return schema.SetNull
	case "d":
		return schema.SetDefault
	}
	return schema.NoAction
}

// deleteTriggers marks tables that have a user trigger on DELETE.
// Triggers cloned to partitions (tgparentid <> 0) do not count twice.
func deleteTriggers(ctx context.Context, tx pgx.Tx, byOID map[oid]*rel) error {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT g.tgrelid
		FROM pg_catalog.pg_trigger g
		JOIN pg_catalog.pg_class c ON c.oid = g.tgrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE NOT g.tgisinternal AND g.tgenabled <> 'D' AND (g.tgtype & 8) <> 0
		  AND g.tgparentid = 0 AND `+relFilter)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var o oid
		if err := rows.Scan(&o); err != nil {
			return err
		}
		if r := byOID[o]; r != nil && !r.partition {
			r.table.DeleteTrigger = true
		}
	}
	return rows.Err()
}

func enums(ctx context.Context, tx pgx.Tx) ([]schema.Enum, error) {
	rows, err := tx.Query(ctx, `
		SELECT n.nspname, t.typname, e.enumlabel
		FROM pg_catalog.pg_enum e
		JOIN pg_catalog.pg_type t ON t.oid = e.enumtypid
		JOIN pg_catalog.pg_namespace n ON n.oid = t.typnamespace
		WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
		  AND NOT EXISTS (
			SELECT 1 FROM pg_catalog.pg_depend d
			WHERE d.classid = 'pg_catalog.pg_type'::regclass
			  AND d.objid = t.oid AND d.deptype = 'e')
		ORDER BY n.nspname, t.typname, e.enumsortorder`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []schema.Enum
	for rows.Next() {
		var sch, name, label string
		if err := rows.Scan(&sch, &name, &label); err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].Schema == sch && out[n-1].Name == name {
			out[n-1].Values = append(out[n-1].Values, label)
			continue
		}
		out = append(out, schema.Enum{Schema: sch, Name: name, Values: []string{label}})
	}
	return out, rows.Err()
}
