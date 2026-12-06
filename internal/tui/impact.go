package tui

import (
	"strings"

	"github.com/awalvie/dovetail/internal/impact"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/x/ansi"
)

// openImpact shows the delete impact of the focused table in the right
// pane. Esc goes back to the mode that was open.
func (m *Model) openImpact() {
	if m.mode == modeImpact || m.focused() == nil {
		return
	}
	m.back, m.mode, m.scroll = m.mode, modeImpact, 0
}

// closeImpact leaves the delete impact.
func (m *Model) closeImpact() {
	m.mode, m.scroll = m.back, 0
}

// innerWidth is the width inside the right pane.
func (m *Model) innerWidth() int { return m.rightWidth() - 2 }

// impactLines draws the delete impact of a table, wrapped to the pane.
func (m *Model) impactLines(t *schema.Table) []string {
	if t.Kind == schema.KindView || t.Kind == schema.KindMaterializedView {
		return []string{" " + m.st.paint(m.st.dim, "A "+t.Kind.String()+" holds no rows to delete.")}
	}
	var out []string
	notes := false
	iw := max(m.innerWidth()-1, 1) // one column of padding
	for i, l := range render.ImpactLines(m.s, impact.Of(m.s, t)) {
		wrapped := strings.Split(ansi.Hardwrap(ansi.Wordwrap(l, iw, ""), iw, true), "\n")
		for _, w := range wrapped {
			switch {
			case i == 0:
				w = m.st.paint(m.st.accent, w)
			case l == render.SQLiteNote:
				w = m.st.paint(m.st.hub, w) // yellow: this one matters
			case notes:
				w = m.st.paint(m.st.dim, w)
			}
			out = append(out, " "+w)
		}
		if l == "" {
			notes = true
		}
	}
	return out
}

// paneLines are the scrolling lines of the right pane in this mode.
func (m *Model) paneLines(t *schema.Table) []string {
	switch m.mode {
	case modeImpact:
		return m.impactLines(t)
	case modeDiagram:
		lines, _ := m.diagramLines(t, m.paneWidth(), m.paneRows())
		return lines
	}
	return m.detailLines(t)
}
