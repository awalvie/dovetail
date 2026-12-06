package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/awalvie/dovetail/internal/impact"
	"github.com/awalvie/dovetail/internal/schema"
)

// LimitsNote says what a delete impact does not know.
const LimitsNote = "Limits: this follows foreign key rules only. It counts no rows. " +
	"Triggers, rules, deferred keys and keys that are not enforced can change the result."

// SQLiteNote warns that SQLite ignores foreign keys by default.
const SQLiteNote = "Warning: SQLite applies foreign keys only when a connection runs " +
	"PRAGMA foreign_keys = ON. It is off by default, so your app may not follow these rules."

// ImpactLines prints a delete impact as text lines: the tree, then the
// notes.
func ImpactLines(s *schema.Schema, tree *impact.Tree) []string {
	root := Label(s, tree.Root)
	lines := []string{root}
	if tree.Trigger {
		lines[0] += "  (runs a trigger on delete)"
	}
	if len(tree.Nodes) == 0 {
		lines = append(lines, "  No table refers to "+root+" with an enforced key. A delete here changes no other table.")
	}
	lines = append(lines, impactNodes(s, tree.Nodes, 1)...)
	lines = append(lines, "", LimitsNote)
	if tree.SQLite {
		lines = append(lines, SQLiteNote)
	}
	return lines
}

func impactNodes(s *schema.Schema, nodes []*impact.Node, depth int) []string {
	var lines []string
	for _, n := range nodes {
		l := fmt.Sprintf("%s%-13s%s", strings.Repeat("  ", depth), n.Action, Label(s, n.Table))
		cols := n.Columns
		if n.Action == impact.Removes || n.Action == impact.MayBlock {
			cols = n.Key.ChildColumns()
		}
		l += " (" + strings.Join(cols, ", ") + ")"
		if n.Action == impact.MayBlock {
			l += "  " + n.Key.OnDelete.String()
		}
		if n.Trigger {
			l += "  runs a trigger on delete"
		}
		if n.Cycle {
			l += "  cycle: already above, not followed"
		}
		lines = append(lines, l)
		lines = append(lines, impactNodes(s, n.Children, depth+1)...)
	}
	return lines
}

// Impact writes the delete impact of a table as plain text.
func Impact(w io.Writer, s *schema.Schema, tree *impact.Tree) error {
	_, err := io.WriteString(w, "Delete impact of "+strings.Join(ImpactLines(s, tree), "\n")+"\n")
	return err
}
