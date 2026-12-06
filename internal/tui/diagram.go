package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/schema"
)

// diagramLines draws the table view diagram of t, w cells wide. It
// returns every line; the pane shows a window of them.
func (m *Model) diagramLines(t *schema.Table, w, h int) []string {
	unicode := m.g.hub == "◆"
	g := diagram.Layout(m.s, t, w, h, diagram.Options{Unicode: unicode})
	cs := glyph.ASCII
	if unicode {
		cs = glyph.Unicode
	}
	return g.Render(cs, m.paintCell)
}

// paintCell maps a diagram style to a terminal style.
func (m *Model) paintCell(s glyph.Style, text string) string {
	switch s {
	case diagram.Dim:
		return m.st.do(m.st.dim, text)
	case diagram.Focus:
		return m.st.do(m.st.accent, text)
	case diagram.Cascade:
		return m.st.do(lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(1)), text)
	case diagram.SetNull:
		return m.st.do(m.st.hub, text)
	}
	return text
}
