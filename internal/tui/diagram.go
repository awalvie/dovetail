package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/x/ansi"
)

// diagramLines draws the table view diagram of t, w cells wide. It
// returns every line, and the line of the selected neighbour or -1;
// the pane shows a window of the lines.
func (m *Model) diagramLines(t *schema.Table, w, h int) ([]string, int) {
	unicode := m.g.unicode
	g, row := diagram.Layout(m.s, t, m.sel, w, h, diagram.Options{Unicode: unicode})
	set := glyph.ASCII
	if unicode {
		set = glyph.Unicode
	}
	return m.centred(g.Render(set, m.paintCell), row, w, h)
}

// centred puts a diagram that is smaller than its pane in the middle of
// it, across and down. A diagram that needs the whole pane stays put. It
// returns the lines and the shifted row.
func (m *Model) centred(lines []string, row, w, h int) ([]string, int) {
	first, last, indent, width := -1, -1, w, 0
	for i, l := range lines {
		p := strings.TrimRight(ansi.Strip(l), " ")
		if p == "" {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
		indent = min(indent, len(p)-len(strings.TrimLeft(p, " ")))
		width = max(width, ansi.StringWidth(p))
	}
	if first < 0 {
		return lines, row
	}
	out := lines
	if shift := (w-(width-indent))/2 - indent; shift > 0 {
		out = make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.Repeat(" ", shift) + ansi.Truncate(l, w-shift, "")
		}
	}
	if len(out) > h {
		return out, row
	}
	top := max((h-(last-first+1))/2, 0)
	body := append(make([]string, top, h), out[first:last+1]...)
	for len(body) < h {
		body = append(body, "")
	}
	if row >= 0 {
		row += top - first
	}
	return body, row
}

// paintCell maps a diagram style to a terminal style.
func (m *Model) paintCell(s glyph.Style, text string) string {
	switch s {
	case diagram.Dim:
		return m.st.paint(m.st.dim, text)
	case diagram.Focus:
		return m.st.paint(m.st.accent, text)
	case diagram.Cascade:
		return m.st.paint(lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(1)), text)
	case diagram.SetNull:
		return m.st.paint(m.st.hub, text)
	case diagram.Select:
		return m.st.paint(m.st.hub.Bold(true), text)
	}
	return text
}

// diagramFocused reports whether h/j/k/l select neighbours: the diagram
// is in the right pane and the right pane has the keys.
func (m *Model) diagramFocused() bool {
	return m.focus == paneDetail && m.mode == modeDiagram && m.focused() != nil
}

// resetNav drops the selection and the breadcrumb. Moving in the table
// list starts a new path.
func (m *Model) resetNav() {
	m.sel, m.trail = diagram.Selection{}, nil
}

// selectKey moves the selection with h, j, k or l.
func (m *Model) selectKey(k string) {
	t := m.focused()
	ps, kids := diagram.Items(m.s, t)
	side := func(s diagram.Side) []diagram.Item {
		if s == diagram.Parents {
			return ps
		}
		return kids
	}
	switch k {
	case "h", "left":
		switch {
		case m.sel.Side == diagram.Children:
			m.sel = diagram.Selection{}
		case m.sel.Side == diagram.NoSide && len(ps) > 0:
			m.sel = diagram.Selection{Side: diagram.Parents}
		case m.sel.Side == diagram.NoSide:
			m.focusList() // nothing to the left: back to the list
			return
		}
	case "l", "right":
		switch {
		case m.sel.Side == diagram.Parents:
			m.sel = diagram.Selection{}
		case m.sel.Side == diagram.NoSide && len(kids) > 0:
			m.sel = diagram.Selection{Side: diagram.Children}
		}
	case "j", "down", "k", "up":
		if m.sel.Side == diagram.NoSide {
			if k == "j" || k == "down" {
				m.step(1)
			} else {
				m.step(-1)
			}
			return
		}
		d := 1
		if k == "k" || k == "up" {
			d = -1
		}
		m.sel.Index = max(min(m.sel.Index+d, len(side(m.sel.Side))-1), 0)
	}
	m.showSelection(t)
}

// showSelection scrolls the diagram so that the selected neighbour shows.
func (m *Model) showSelection(t *schema.Table) {
	if m.sel.Side == diagram.NoSide {
		return
	}
	h := m.paneRows()
	_, row := m.diagramLines(t, m.paneWidth(), h)
	switch {
	case row < 0:
	case row < m.scroll+1:
		m.scroll = max(row-1, 0)
	case row >= m.scroll+h-1:
		m.scroll = row - h + 2
	}
	m.clampScroll()
}

// enter centres the diagram on the selected neighbour.
func (m *Model) enter() {
	t := m.focused()
	if t == nil || m.sel.Side == diagram.NoSide {
		return
	}
	ps, kids := diagram.Items(m.s, t)
	items := ps
	if m.sel.Side == diagram.Children {
		items = kids
	}
	if m.sel.Index >= len(items) {
		return
	}
	if m.goTo(items[m.sel.Index].Table.ID) {
		m.trail = append(m.trail, t.ID)
	}
}

// goBack goes to the table before the last Enter.
func (m *Model) goBack() {
	if len(m.trail) == 0 {
		return
	}
	id := m.trail[len(m.trail)-1]
	if m.goTo(id) {
		m.trail = m.trail[:len(m.trail)-1]
	}
}

// goTo puts the cursor of the table list on a table. It clears the
// filter when that hides the table. It reports whether the table is
// listed.
func (m *Model) goTo(id schema.TableID) bool {
	find := func() int {
		for i, r := range m.visibleRows() {
			if r.selectable() && r.e.t.ID == id {
				return i
			}
		}
		return -1
	}
	i := find()
	if i < 0 && m.filter != "" {
		m.setFilter("")
		i = find()
	}
	if i < 0 {
		return false
	}
	m.cursor, m.scroll, m.sel = i, 0, diagram.Selection{}
	m.fitList()
	return true
}
