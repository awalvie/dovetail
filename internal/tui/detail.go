package tui

import (
	"fmt"
	"strings"

	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
)

// rightPane returns the title and the lines of the right pane, for an
// inside of w x h. This is the one place that picks the view.
func (m *Model) rightPane(w, h int) (string, []string) {
	t := m.focused()
	if t == nil {
		return "Table view", m.centre([]string{m.st.paint(m.st.dim, m.emptyText())}, w, h)
	}
	switch m.mode {
	case modeImpact:
		lines := m.impactLines(t)
		return m.title2(t, strings.TrimSpace("Delete impact "+m.scrollTitle(len(lines), h))), m.window(lines, h)
	}
	lines := m.paneLines(t)
	if m.statusShown() {
		// The last row tells the selected edge, with its rule.
		arrow := "→"
		if !m.g.unicode {
			arrow = "->"
		}
		h--
		win := m.window(lines, h)
		for len(win) < h {
			win = append(win, "")
		}
		status := m.st.paint(m.st.dim, " "+diagram.Describe(m.s, t, m.sel, arrow))
		return m.title2(t, m.scrollTitle(len(lines), h)), append(win, status)
	}
	return m.title2(t, m.scrollTitle(len(lines), h)), m.window(lines, h)
}

// emptyText is the message of a pane with no table to show.
func (m *Model) emptyText() string {
	if m.total() == 0 {
		return "This database has no tables."
	}
	return "No table to show."
}

// statusShown reports whether the right pane keeps its last row for the
// selected edge.
func (m *Model) statusShown() bool {
	return m.mode == modeDiagram && m.sel.Side != diagram.NoSide
}

// paneRows is the number of lines of the right pane that show the
// diagram or the detail text.
func (m *Model) paneRows() int {
	if m.statusShown() {
		return m.bodyHeight() - 3
	}
	return m.bodyHeight() - 2
}

// title2 is the title of the right pane: the table, then a note.
func (m *Model) title2(t *schema.Table, note string) string {
	n := m.noteOf(t, note)
	if n == "" {
		return m.crumb(t)
	}
	return m.crumb(t) + "\t" + n
}

// noteOf is the dim note of a pane title: the kind, the counts of
// parents and children, then note.
func (m *Model) noteOf(t *schema.Table, note string) string {
	var parts []string
	if t.Kind != schema.KindTable {
		parts = append(parts, t.Kind.String())
	}
	if t.Kind == schema.KindTable || t.Kind == schema.KindPartitioned {
		parts = append(parts, count(m.parents(t), "parent"), count(m.s.ChildTables(t.ID), "child"))
	}
	if note != "" {
		parts = append(parts, note)
	}
	return strings.Join(parts, " "+m.g.hubSep()+" ")
}

// crumb is the path that Enter followed, ending at t. A long path keeps
// its last tables.
func (m *Model) crumb(t *schema.Table) string {
	const keep = 5
	sep := " → "
	if !m.g.unicode {
		sep = " -> "
	}
	ids := append(append([]schema.TableID(nil), m.trail...), t.ID)
	var out []string
	if len(ids) > keep {
		out = append(out, m.g.Ellipsis)
		ids = ids[len(ids)-keep:]
	}
	for _, id := range ids {
		if x := m.s.Tables[id]; x != nil {
			out = append(out, render.Label(m.s, x))
		}
	}
	return strings.Join(out, sep)
}

func (m *Model) parents(t *schema.Table) int {
	n := 0
	for _, fk := range t.ForeignKeys {
		if fk.Parent != "" && fk.Parent != t.ID { // a self reference is a note, not a parent
			n++
		}
	}
	return n
}

// paneWidth is the inside width of the right pane.
func (m *Model) paneWidth() int { return m.rightWidth() - 2 }

// detailLines is detail mode: the text panes of one table, stacked.
func (m *Model) detailLines(t *schema.Table) []string {
	var out []string
	section := func(title, text string) {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, m.st.paint(m.st.accent, title))
		for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
			out = append(out, "  "+l)
		}
	}
	kind := t.Kind.String()
	if t.Partitions > 0 {
		kind += fmt.Sprintf(", %d partitions", t.Partitions)
	}
	meta := kind
	if r := render.Rows(t); r != "" {
		meta += ", rows " + r
	}
	if t.DeleteTrigger {
		meta += ", runs a trigger on delete"
	}
	section("Table", meta)
	section("Columns", render.ColumnsMarked(t))
	if len(t.Indexes) > 0 {
		section("Indexes", render.IndexesText(t))
	}
	if e := render.EnumsText(m.s, t); e != "" {
		section("Enums", e)
	}
	if len(t.Checks) > 0 {
		section("Checks", render.ChecksText(t))
	}
	if t.Kind != schema.KindView && t.Kind != schema.KindMaterializedView {
		if len(t.ForeignKeys) == 0 && len(m.s.Incoming(t.ID)) == 0 {
			section("Relations", "No relations: isolated table.")
		} else {
			section("Parents", render.ParentsText(m.s, t))
			section("Children", render.ChildrenText(m.s, t))
		}
	}
	for i, l := range out {
		out[i] = " " + l // one column of padding
	}
	return out
}

// canScroll reports whether the right pane has more than one page.
func (m *Model) canScroll() bool {
	t := m.focused()
	return t != nil && len(m.paneLines(t)) > m.paneRows()
}

func (m *Model) clampScroll() {
	t := m.focused()
	if t == nil || m.tooSmall() {
		m.scroll = 0
		return
	}
	m.scroll = max(min(m.scroll, len(m.paneLines(t))-m.paneRows()), 0)
}

func (m *Model) scrollTitle(n, h int) string {
	if n <= h {
		return ""
	}
	return fmt.Sprintf("%d-%d/%d", m.scroll+1, min(m.scroll+h, n), n)
}

// window returns the h lines of the detail pane that show now.
func (m *Model) window(lines []string, h int) []string {
	top := max(min(m.scroll, len(lines)-h), 0)
	return lines[top:min(top+h, len(lines))]
}

// count formats a number with a noun: "1 parent", "2 parents". The
// plural of child is children.
func count(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	if noun == "child" {
		return fmt.Sprintf("%d children", n)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
