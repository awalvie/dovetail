package render

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/awalvie/dovetail/internal/schema"
)

// Mermaid writes the schema as a Mermaid erDiagram. It holds tables and
// partitioned tables; views and partitions are left out, and so are keys
// without a parent.
func Mermaid(w io.Writer, s *schema.Schema) error {
	var tables []*schema.Table
	for _, t := range s.Tables {
		if t.Kind == schema.KindTable || t.Kind == schema.KindPartitioned {
			tables = append(tables, t)
		}
	}
	sort.Slice(tables, func(i, j int) bool {
		a, b := Label(s, tables[i]), Label(s, tables[j])
		if a != b {
			return a < b
		}
		return tables[i].ID < tables[j].ID
	})

	var b strings.Builder
	b.WriteString("erDiagram\n")
	for _, t := range tables {
		fk := map[string]bool{}
		for _, k := range t.ForeignKeys {
			for _, c := range k.ChildColumns() {
				fk[c] = true
			}
		}
		fmt.Fprintf(&b, "    %s {\n", mermaidName(Label(s, t)))
		for _, c := range t.Columns {
			var keys []string
			if c.PKPos > 0 {
				keys = append(keys, "PK")
			}
			if fk[c.Name] {
				keys = append(keys, "FK")
			}
			fmt.Fprintf(&b, "        %s %s", mermaidType(c.Type), mermaidAttr(c.Name))
			if len(keys) > 0 {
				b.WriteString(" " + strings.Join(keys, ", "))
			}
			b.WriteString("\n")
		}
		b.WriteString("    }\n")
	}
	for _, t := range tables {
		for _, k := range t.ForeignKeys {
			p, ok := s.Tables[k.Parent]
			if !ok || k.Parent == "" {
				continue
			}
			left := "||"
			if fkNullable(t, k) {
				left = "|o"
			}
			right := "o{"
			if k.OneToOne {
				right = "o|"
			}
			// The label is the key columns for every database: PostgreSQL
			// names its keys and SQLite does not.
			name := strings.Join(k.ChildColumns(), ", ")
			fmt.Fprintf(&b, "    %s %s--%s %s : %s\n",
				mermaidName(Label(s, p)), left, right, mermaidName(Label(s, t)), mermaidQuote(name))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// fkNullable is true when a child row may have no parent: any key column
// can be NULL.
func fkNullable(t *schema.Table, k schema.ForeignKey) bool {
	for _, name := range k.ChildColumns() {
		for _, c := range t.Columns {
			if c.Name == name && c.Nullable {
				return true
			}
		}
	}
	return false
}

var (
	reMermaidID   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reMermaidJunk = regexp.MustCompile(`[^A-Za-z0-9_]+`)
)

// mermaidName returns an entity name: bare when Mermaid takes it, else quoted.
func mermaidName(n string) string {
	if reMermaidID.MatchString(n) {
		return n
	}
	return mermaidQuote(n)
}

func mermaidQuote(n string) string {
	return `"` + strings.ReplaceAll(n, `"`, "'") + `"`
}

// mermaidAttr returns an attribute name. Mermaid takes letters, digits and
// underscores, and the name must not start with a digit.
func mermaidAttr(n string) string {
	n = strings.Trim(reMermaidJunk.ReplaceAllString(n, "_"), "_")
	if n == "" || (n[0] >= '0' && n[0] <= '9') {
		n = "_" + n
	}
	return n
}

// mermaidType returns an attribute type: one word, with no spaces or commas.
func mermaidType(t string) string {
	t = strings.TrimSpace(t)
	if t == "" {
		return "unknown"
	}
	return mermaidAttr(strings.ReplaceAll(t, "[]", "_array"))
}
