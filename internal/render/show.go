// Package render turns the schema model into text.
package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/awalvie/dovetail/internal/schema"
)

// Show writes a table as plain text: its columns, then its relations.
func Show(w io.Writer, s *schema.Schema, t *schema.Table) error {
	var b strings.Builder
	kind := t.Kind.String()
	if t.Partitions > 0 {
		kind += fmt.Sprintf(", %d %s", t.Partitions, plural(t.Partitions, "partition", "partitions"))
	}
	fmt.Fprintf(&b, "%s\n\nkind: %s\n", Label(s, t), kind)
	if r := Rows(t); r != "" {
		fmt.Fprintf(&b, "rows: %s\n", r)
	}
	if t.DeleteTrigger {
		b.WriteString("triggers: runs on delete\n")
	}
	b.WriteString("\n")
	b.WriteString(ColumnsText(t))
	if len(t.Checks) > 0 {
		b.WriteString("\nCHECKS\n" + ChecksText(t))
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

// RuleWord says what a delete of the parent does to the child rows, in
// the words of the delete impact: removes, nulls, sets default or blocks.
func RuleWord(r schema.Rule) string {
	switch r {
	case schema.Cascade:
		return "removes"
	case schema.SetNull:
		return "nulls"
	case schema.SetDefault:
		return "sets default"
	}
	return "blocks"
}

// DeleteWord is RuleWord of the ON DELETE rule of a key, with " (deferred)"
// when the key is deferrable.
func DeleteWord(fk *schema.ForeignKey) string {
	w := RuleWord(fk.OnDelete)
	if fk.Deferrable {
		w += " (deferred)"
	}
	return w
}

// Rows formats a row estimate: "~N", or "" when the catalog has none.
func Rows(t *schema.Table) string {
	if !t.Rows.Known {
		return ""
	}
	return fmt.Sprintf("~%d", t.Rows.Count)
}

// relations writes the parents and the children of a table.
func relations(b *strings.Builder, s *schema.Schema, t *schema.Table) error {
	if len(t.ForeignKeys) == 0 && len(s.Incoming(t.ID)) == 0 {
		b.WriteString("\nNo relations: isolated table.\n")
		return nil
	}
	b.WriteString("\nPARENTS\n" + ParentsText(s, t))
	b.WriteString("\nCHILDREN\n" + ChildrenText(s, t))
	return nil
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

// Label is the name of a table. It has the schema in front when the
// schema is not public, or when two schemas hold a table of that name.
func Label(s *schema.Schema, t *schema.Table) string {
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
