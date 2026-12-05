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
	name := t.Name
	if t.Schema != "" {
		name = t.Schema + "." + t.Name
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nkind: %s\nrows: %s\n\n", name, t.Kind, rows(t))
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
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.Name, typ, null, pk)
	}
	if err := tw.Flush(); err != nil {
		return err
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
			x.Child.Name, strings.Join(x.Key.ChildColumns(), ", "),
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
