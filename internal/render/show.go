// Package render turns the schema model into text.
package render

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/awalvie/dovetail/internal/schema"
)

// Show writes a table as plain text: its columns, then its relations.
func Show(w io.Writer, s *schema.Schema, t *schema.Table) error {
	var b strings.Builder
	kind := t.Kind.String()
	if t.Partitions > 0 {
		kind += fmt.Sprintf(", %d %s", t.Partitions, plural(t.Partitions, "partition", "partitions"))
	}
	fmt.Fprintf(&b, "%s\n\nkind: %s\nrows: %s\n", label(s, t), kind, rows(t))
	if t.DeleteTrigger {
		b.WriteString("triggers: runs on delete\n")
	}
	b.WriteString("\n")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "COLUMN\tTYPE\tNULL\tPK")
	for _, c := range t.Columns {
		null, pk := "no", ""
		if c.Nullable {
			null = "yes"
		}
		if c.PKPos > 0 {
			pk = "yes"
		}
		typ := c.Type
		if typ == "" {
			typ = "-"
		}
		if c.Generated {
			typ += " (generated)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.Name, typ, null, pk)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(t.Checks) > 0 {
		b.WriteString("\nCHECKS\n")
		for _, c := range t.Checks {
			fmt.Fprintf(&b, "%s  %s\n", c.Name, c.Expr)
		}
	}
	if t.Kind != schema.KindView && t.Kind != schema.KindMaterializedView {
		if err := relations(&b, s, t); err != nil {
			return err
		}
	}
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n"))
	return err
}

// rows formats a row estimate: "~N" or "?" when the catalog has none.
func rows(t *schema.Table) string {
	if !t.Rows.Known {
		return "?"
	}
	return fmt.Sprintf("~%d", t.Rows.Count)
}

// relations writes the parents and the children of a table.
func relations(b *strings.Builder, s *schema.Schema, t *schema.Table) error {
	in := s.Incoming(t.ID)
	if len(t.ForeignKeys) == 0 && len(in) == 0 {
		b.WriteString("\nNo relations: isolated table.\n")
		return nil
	}
	b.WriteString("\nPARENTS\n")
	tw := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "COLUMNS\tTABLE\tON DELETE\tROWS\tNOTES")
	for i := range t.ForeignKeys {
		fk := &t.ForeignKeys[i]
		other, orows := fk.ParentName, "?"
		if p := s.Tables[fk.Parent]; p != nil {
			orows = rows(p)
			other = label(s, p)
		}
		if fk.Parent != "" {
			other += " (" + strings.Join(fk.ParentColumns(), ", ") + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", strings.Join(fk.ChildColumns(), ", "),
			other, fk.OnDelete, orows, notes(fk))
	}
	if len(t.ForeignKeys) == 0 {
		fmt.Fprintln(tw, "none")
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	b.WriteString("\nCHILDREN\n")
	tw = tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "COLUMNS\tTABLE\tON DELETE\tROWS\tNOTES")
	for _, x := range in {
		fmt.Fprintf(tw, "%s\t%s (%s)\t%s\t%s\t%s\n", strings.Join(x.Key.ParentColumns(), ", "),
			label(s, x.Child), strings.Join(x.Key.ChildColumns(), ", "),
			x.Key.OnDelete, rows(x.Child), notes(x.Key))
	}
	if len(in) == 0 {
		fmt.Fprintln(tw, "none")
	}
	return tw.Flush()
}

func notes(fk *schema.ForeignKey) string {
	var n []string
	if fk.Broken {
		n = append(n, "broken")
	}
	if fk.OneToOne {
		n = append(n, "one-to-one")
	}
	if fk.OnUpdate != schema.NoAction {
		n = append(n, "ON UPDATE "+fk.OnUpdate.String())
	}
	if len(fk.SetColumns) > 0 {
		n = append(n, "sets "+strings.Join(fk.SetColumns, ", "))
	}
	if fk.Deferrable {
		n = append(n, "deferrable")
	}
	if !fk.Validated {
		n = append(n, "not validated")
	}
	if !fk.Enforced {
		n = append(n, "not enforced")
	}
	return strings.Join(n, "; ")
}

// label is the name of a table. It has the schema in front when the
// schema is not public, or when two schemas hold a table of that name.
func label(s *schema.Schema, t *schema.Table) string {
	if t.Schema == "" || (t.Schema == "public" && len(s.Find(t.Name)) == 1) {
		return t.Name
	}
	return t.Schema + "." + t.Name
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
