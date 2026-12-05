// Package schema is the database-neutral model of a database schema.
// Every view and command reads this model and nothing else.
package schema

// TableID identifies a table in the catalog. It is not the table name:
// two schemas can hold tables with the same name.
type TableID string

// Schema is one snapshot of a database catalog.
type Schema struct {
	Tables map[TableID]*Table
}

// Table is one table.
type Table struct {
	ID      TableID
	Schema  string // empty when the database has no schemas
	Name    string
	Columns []Column
}

// Column is one column of a table, in table order.
type Column struct {
	Name     string
	Type     string
	Nullable bool
	// PKPos is the 1-based place of the column in the primary key.
	// It is 0 when the column is not in the primary key.
	PKPos int
}

// New returns an empty schema.
func New() *Schema {
	return &Schema{Tables: map[TableID]*Table{}}
}

// Find returns the tables that have the given name, in any schema.
func (s *Schema) Find(name string) []*Table {
	var found []*Table
	for _, t := range s.Tables {
		if t.Name == name {
			found = append(found, t)
		}
	}
	return found
}
