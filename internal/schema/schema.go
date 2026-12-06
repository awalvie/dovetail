// Package schema is the database-neutral model of a database schema.
// Every view and command reads this model and nothing else.
package schema

import (
	"sort"
	"strings"
)

// TableID identifies a table in the catalog. It is not the table name:
// two schemas can hold tables with the same name.
type TableID string

// Schema is one snapshot of a database catalog.
type Schema struct {
	// Dialect is the database that the schema came from.
	Dialect Dialect
	Tables  map[TableID]*Table
	// Enums are the enum types of the database, if it has any.
	Enums []Enum
}

// Dialect names a database product.
type Dialect int

const (
	PostgreSQL Dialect = iota
	SQLite
)

// Enum is an enum type and its values in sort order.
type Enum struct {
	Schema string
	Name   string
	Values []string
}

// Kind is the kind of a table-like object.
type Kind int

const (
	KindTable Kind = iota
	KindView
	KindMaterializedView
	KindPartitioned // parent of partitions
	KindPartition
)

func (k Kind) String() string {
	switch k {
	case KindView:
		return "view"
	case KindMaterializedView:
		return "materialized view"
	case KindPartitioned:
		return "partitioned table"
	case KindPartition:
		return "partition"
	}
	return "table"
}

// RowEstimate is a row count from catalog statistics. The reader never
// counts rows. Known is false when the catalog has no estimate.
type RowEstimate struct {
	Count int64
	Known bool
}

// Table is one table, view or partition.
type Table struct {
	ID      TableID
	Schema  string // empty when the database has no schemas
	Name    string
	Kind    Kind
	Parent  TableID // for a partition: the partitioned table
	Rows    RowEstimate
	Columns []Column
	Indexes []Index // includes the primary key
	// ForeignKeys are the keys that leave this table, in catalog order.
	ForeignKeys []ForeignKey
	Checks      []Check
	// Partitions counts the partitions folded under a partitioned table.
	Partitions int
	// DeleteTrigger is true when a trigger runs on delete.
	DeleteTrigger bool
}

// Check is a CHECK constraint.
type Check struct {
	Name string
	// Expr is the condition, as the database prints it.
	Expr string
}

// Column is one column of a table, in table order.
type Column struct {
	Name     string
	Type     string
	Nullable bool
	// PKPos is the 1-based place of the column in the primary key.
	// It is 0 when the column is not in the primary key.
	PKPos int
	// Generated is true for a column the database computes.
	Generated bool
}

// Index is one index of a table.
type Index struct {
	Name    string
	Columns []string // key columns in order; an expression key is empty
	Unique  bool
	Primary bool
	// Partial is true for an index with a WHERE clause.
	Partial bool
	// Expression is true when a key is an expression, not a column.
	Expression bool
}

// Rule is an ON DELETE or ON UPDATE action.
type Rule int

const (
	NoAction Rule = iota
	Restrict
	Cascade
	SetNull
	SetDefault
)

func (r Rule) String() string {
	switch r {
	case Restrict:
		return "RESTRICT"
	case Cascade:
		return "CASCADE"
	case SetNull:
		return "SET NULL"
	case SetDefault:
		return "SET DEFAULT"
	}
	return "NO ACTION"
}

// ColumnPair joins one column of the child to one column of the parent.
type ColumnPair struct {
	Child  string
	Parent string
}

// ForeignKey is one foreign key, owned by its child table.
type ForeignKey struct {
	Name string // empty when the database does not name the key
	// Pairs are in key order.
	Pairs []ColumnPair
	// Parent is the parent table. It is empty when the key is broken
	// because the parent does not exist; ParentName then holds the name
	// the key used.
	Parent     TableID
	ParentName string
	OnDelete   Rule
	OnUpdate   Rule
	// SetColumns limits SET NULL and SET DEFAULT to some columns.
	// Empty means all columns of the key.
	SetColumns []string
	Deferrable bool
	// Validated is false when existing rows may break the key.
	Validated bool
	// Enforced is false when the database does not check the key.
	Enforced bool
	// Broken is true when the parent is missing or the parent columns
	// are not unique.
	Broken bool
	// OneToOne is true when the child columns match a full unique index.
	OneToOne bool
}

// ChildColumns returns the child side of the key, in key order.
func (f *ForeignKey) ChildColumns() []string {
	cols := make([]string, len(f.Pairs))
	for i, p := range f.Pairs {
		cols[i] = p.Child
	}
	return cols
}

// ParentColumns returns the parent side of the key, in key order.
func (f *ForeignKey) ParentColumns() []string {
	cols := make([]string, len(f.Pairs))
	for i, p := range f.Pairs {
		cols[i] = p.Parent
	}
	return cols
}

// Incoming is a foreign key seen from its parent.
type Incoming struct {
	Child *Table
	Key   *ForeignKey
}

// New returns an empty schema.
func New() *Schema {
	return &Schema{Tables: map[TableID]*Table{}}
}

// Find returns the tables that have the given name, in any schema.
// A name of the form schema.table matches in that schema only.
func (s *Schema) Find(name string) []*Table {
	var found []*Table
	for _, t := range s.Tables {
		if t.Name == name || (t.Schema != "" && t.Schema+"."+t.Name == name) {
			found = append(found, t)
		}
	}
	return found
}

// Incoming returns the keys that point at the table, sorted by child
// and by the first child column. Keys without a parent never appear.
func (s *Schema) Incoming(id TableID) []Incoming {
	var in []Incoming
	for _, t := range s.Tables {
		for i := range t.ForeignKeys {
			if t.ForeignKeys[i].Parent == id {
				in = append(in, Incoming{Child: t, Key: &t.ForeignKeys[i]})
			}
		}
	}
	sort.SliceStable(in, func(a, b int) bool {
		ca, cb := in[a].Child, in[b].Child
		if ca.Schema != cb.Schema {
			return ca.Schema < cb.Schema
		}
		if ca.Name != cb.Name {
			return ca.Name < cb.Name
		}
		if ca.ID != cb.ID {
			return ca.ID < cb.ID
		}
		return in[a].Key.Pairs[0].Child < in[b].Key.Pairs[0].Child
	})
	return in
}

// Children returns the keys of other tables that point at the table: Incoming
// without the self references. A self reference is not a child; views show
// it as a note.
func (s *Schema) Children(id TableID) []Incoming {
	var out []Incoming
	for _, in := range s.Incoming(id) {
		if in.Child.ID != id {
			out = append(out, in)
		}
	}
	return out
}

// ChildTables counts the tables that point at the table, each once however
// many keys it has. Self references do not count.
func (s *Schema) ChildTables(id TableID) int {
	seen := map[TableID]bool{}
	for _, in := range s.Children(id) {
		seen[in.Child.ID] = true
	}
	return len(seen)
}

// HasUniqueOn reports whether a unique index (or the primary key) covers
// exactly the given columns, in any order. Partial and expression
// indexes do not count.
func (t *Table) HasUniqueOn(cols []string) bool {
	for _, ix := range t.Indexes {
		if !ix.Unique || ix.Partial || ix.Expression || len(ix.Columns) != len(cols) {
			continue
		}
		if sameSet(ix.Columns, cols) {
			return true
		}
	}
	return false
}

// IsForeignKeyColumn reports whether the column is part of a foreign key
// of the table.
func (t *Table) IsForeignKeyColumn(name string) bool {
	for _, fk := range t.ForeignKeys {
		for _, p := range fk.Pairs {
			if strings.EqualFold(p.Child, name) {
				return true
			}
		}
	}
	return false
}

// PrimaryKey returns the primary key columns in key order.
func (t *Table) PrimaryKey() []string {
	for _, ix := range t.Indexes {
		if ix.Primary {
			return ix.Columns
		}
	}
	return nil
}

func sameSet(a, b []string) bool {
	seen := map[string]int{}
	for _, x := range a {
		seen[strings.ToLower(x)]++
	}
	for _, x := range b {
		seen[strings.ToLower(x)]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}
