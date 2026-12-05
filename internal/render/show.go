// Package render turns the schema model into text.
package render

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/awalvie/dovetail/internal/schema"
)

// Show writes the columns of a table as plain text.
func Show(w io.Writer, t *schema.Table) error {
	name := t.Name
	if t.Schema != "" {
		name = t.Schema + "." + t.Name
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", name)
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
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n"))
	return err
}
