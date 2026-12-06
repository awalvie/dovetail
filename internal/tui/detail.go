package tui

import (
	"fmt"
	"strings"

	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
)

// rightPane returns the title and the lines of the right pane, for an
// inside of w x h. This is the one place that picks the view.
//
// The diagram (#7) replaces diagramLines. Delete impact (#10) adds a
// mode here that `x` sets.
func (m *Model) rightPane(w, h int) (string, []string) {
	t := m.focused()
	if t == nil {
		return "Detail", []string{m.st.do(m.st.dim, "No table to show.")}
	}
	switch m.mode {
	case modeImpact:
		lines := m.impactLines(t)
		return m.title2(t, strings.TrimSpace("Delete impact "+m.scrollTitle(len(lines), h))), m.window(lines, h)
	case modeDiagram:
		return m.title2(t, "Diagram"), m.diagramLines(t, w, h)
	}
	lines := m.detailLines(t)
	return m.title2(t, m.scrollTitle(len(lines), h)), m.window(lines, h)
}

// title2 is the title of the right pane: the table, then a note.
func (m *Model) title2(t *schema.Table, note string) string {
	s := render.Label(m.s, t) + "  " + m.g.hubSep() + "  " + t.Kind.String()
	if t.Kind == schema.KindTable || t.Kind == schema.KindPartitioned {
		s += "  " + m.g.hubSep() + "  " + count(m.parents(t), "parent") + "  " + m.g.hubSep() + "  " + count(len(m.s.Incoming(t.ID)), "child")
	}
	if note != "" {
		s += "  " + m.g.hubSep() + "  " + note
	}
	return s
}

func (m *Model) parents(t *schema.Table) int {
	n := 0
	for _, fk := range t.ForeignKeys {
		if fk.Parent != "" {
			n++
		}
	}
	return n
}

// diagramLines is a stub until the diagram exists.
func (m *Model) diagramLines(t *schema.Table, w, h int) []string {
	return []string{
		"",
		m.st.do(m.st.dim, "  The diagram is not built yet."),
		m.st.do(m.st.dim, "  Press c for detail mode."),
	}
}

// detailLines is detail mode: the text panes of one table, stacked.
func (m *Model) detailLines(t *schema.Table) []string {
	var out []string
	section := func(title, text string) {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, m.st.do(m.st.accent, title))
		for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
			out = append(out, "  "+l)
		}
	}
	kind := t.Kind.String()
	if t.Partitions > 0 {
		kind += fmt.Sprintf(", %d partitions", t.Partitions)
	}
	meta := fmt.Sprintf("%s, rows %s", kind, render.Rows(t))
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
	return out
}

// canScroll reports whether the detail pane has more than one page.
func (m *Model) canScroll() bool {
	t := m.focused()
	return t != nil && len(m.paneLines(t)) > m.bodyHeight()-2
}

func (m *Model) clampScroll() {
	t := m.focused()
	if t == nil || m.tooSmall() {
		m.scroll = 0
		return
	}
	m.scroll = max(min(m.scroll, len(m.paneLines(t))-(m.bodyHeight()-2)), 0)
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
