package render

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/awalvie/dovetail/internal/schema"
)

// The functions in this file print one part of a table as aligned text.
// Show and the TUI detail mode share them.

// table aligns rows into columns and drops the space at line ends.
func table(rows [][]string) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// ColumnsText prints the columns of a table, with a header line.
func ColumnsText(t *schema.Table) string { return columns(t, "yes", "no", "yes") }

// ColumnsMarked is ColumnsText with short marks: "?" for a nullable
// column and "PK" for a primary key column.
func ColumnsMarked(t *schema.Table) string { return columns(t, "?", "", "PK") }

func columns(t *schema.Table, nullable, notNull, pkMark string) string {
	rows := [][]string{{"COLUMN", "TYPE", "NULL", "PK"}}
	for _, c := range t.Columns {
		null, pk := notNull, ""
		if c.Nullable {
			null = nullable
		}
		if c.PKPos > 0 {
			pk = pkMark
		}
		typ := c.Type
		if typ == "" {
			typ = "-"
		}
		if c.Generated {
			typ += " (generated)"
		}
		rows = append(rows, []string{c.Name, typ, null, pk})
	}
	return table(rows)
}

// ChecksText prints the CHECK constraints of a table, one per line.
func ChecksText(t *schema.Table) string {
	var b strings.Builder
	for _, c := range t.Checks {
		fmt.Fprintf(&b, "%s  %s\n", c.Name, c.Expr)
	}
	return b.String()
}

// ParentsText prints the keys that leave the table.
func ParentsText(s *schema.Schema, t *schema.Table) string {
	rows := [][]string{{"COLUMNS", "TABLE", "ON DELETE", "ROWS", "NOTES"}}
	for i := range t.ForeignKeys {
		fk := &t.ForeignKeys[i]
		other, orows := fk.ParentName, "?"
		if p := s.Tables[fk.Parent]; p != nil {
			orows = Rows(p)
			other = Label(s, p)
		}
		if fk.Parent != "" {
			other += " (" + strings.Join(fk.ParentColumns(), ", ") + ")"
		}
		rows = append(rows, []string{strings.Join(fk.ChildColumns(), ", "),
			other, fk.OnDelete.String(), orows, notes(fk)})
	}
	if len(t.ForeignKeys) == 0 {
		rows = append(rows, []string{"none"})
	}
	return table(rows)
}

// ChildrenText prints the keys that point at the table.
func ChildrenText(s *schema.Schema, t *schema.Table) string {
	in := s.Incoming(t.ID)
	rows := [][]string{{"COLUMNS", "TABLE", "ON DELETE", "ROWS", "NOTES"}}
	for _, x := range in {
		rows = append(rows, []string{strings.Join(x.Key.ParentColumns(), ", "),
			Label(s, x.Child) + " (" + strings.Join(x.Key.ChildColumns(), ", ") + ")",
			x.Key.OnDelete.String(), Rows(x.Child), notes(x.Key)})
	}
	if len(in) == 0 {
		rows = append(rows, []string{"none"})
	}
	return table(rows)
}

// IndexesText prints the indexes of a table, one per line.
func IndexesText(t *schema.Table) string {
	var rows [][]string
	for _, ix := range t.Indexes {
		kind := "INDEX"
		switch {
		case ix.Primary:
			kind = "PRIMARY KEY"
		case ix.Unique:
			kind = "UNIQUE"
		}
		cols := "(" + strings.Join(ix.Columns, ", ") + ")"
		if ix.Expression {
			cols = "(expression)"
		}
		note := ""
		if ix.Partial {
			note = "partial"
		}
		name := ix.Name
		if name == kind {
			name = "" // SQLite names the key "PRIMARY KEY"
		}
		rows = append(rows, []string{name, kind, cols, note})
	}
	return table(rows)
}

// EnumsText prints the enum types that the columns of a table use, with
// their values. It is empty when no column has an enum type.
func EnumsText(s *schema.Schema, t *schema.Table) string {
	var b strings.Builder
	seen := map[int]bool{}
	for _, c := range t.Columns {
		typ := strings.TrimSuffix(c.Type, "[]")
		for i, e := range s.Enums {
			if seen[i] || (typ != e.Name && typ != e.Schema+"."+e.Name) {
				continue
			}
			seen[i] = true
			name := e.Name
			if e.Schema != "" && e.Schema != "public" {
				name = e.Schema + "." + e.Name
			}
			fmt.Fprintf(&b, "%s  %s\n", name, strings.Join(e.Values, ", "))
		}
	}
	return b.String()
}
