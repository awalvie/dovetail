package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/x/ansi"
)

// listWidth is the outer width of the table list pane.
const listWidth = 28

// styles use the 16 ANSI colours, so they follow the terminal theme.
// Without colour every style leaves text as it is.
type styles struct {
	on                               bool
	bold, dim, accent, hub, view, key, hl lipgloss.Style
}

func newStyles(on bool) styles {
	c := func(n int) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(n)) }
	return styles{
		on:     on,
		bold:   lipgloss.NewStyle().Bold(true),
		dim:    c(8),
		accent: c(6).Bold(true),
		hub:    c(3),
		view:   c(5),
		key:    c(3).Bold(true),
		hl:     lipgloss.NewStyle().Reverse(true),
	}
}

// paint renders text in a style, or leaves it as it is without colour.
func (s styles) paint(st lipgloss.Style, text string) string {
	if !s.on || text == "" {
		return text
	}
	return st.Render(text)
}

// glyphs are the drawing characters: the shared set, and the marks of
// the table list. They fall back to ASCII without colour, because then
// the focus and selection marks must carry the look.
type glyphs struct {
	glyph.Set
	unicode      bool
	cursor, open string
}

func newGlyphs(unicode bool) glyphs {
	if unicode {
		return glyphs{glyph.SetFor(true), true, "▶", "▾"}
	}
	return glyphs{glyph.SetFor(false), false, ">", "v"}
}

// listRowsHeight is the number of table rows that fit in the list pane.
func (m *Model) listRowsHeight() int {
	// Borders, the filter line, a blank line and the note line. On the
	// canvas screen the Neighbours box takes the rows below.
	return m.bodyHeight() - m.nbHeight() - 2 - 2 - 1
}

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.screen())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m *Model) screen() string {
	if m.tooSmall() {
		return m.tooSmallText()
	}
	body := m.body()
	if m.cv.on {
		body = m.canvasBody()
	}
	switch m.overlay {
	case overlayHelp:
		body = m.over(body, m.helpBox())
	case overlayMenu:
		body = m.over(body, m.menuBox())
	}
	top := m.fit(m.st.paint(m.st.bold, " dovetail")+m.st.paint(m.st.dim, "  "+m.g.hubSep()+"  "+m.title), m.w)
	return top + "\n" + strings.Join(body, "\n") + "\n" + m.footer()
}

// selfMark is the mark of a table that refers to itself.
func (m *Model) selfMark() string {
	if m.g.unicode {
		return "↻"
	}
	return "o"
}

func (g glyphs) hubSep() string {
	if g.unicode {
		return "·"
	}
	return "-"
}

// body draws the list and the right pane side by side.
func (m *Model) body() []string {
	h := m.bodyHeight()
	if m.listOnly() {
		return m.listPane(m.w, h)
	}
	rw := m.rightWidth()
	var left []string
	if m.listShown() {
		left = m.listPane(listWidth, h)
	}
	title, lines := m.rightPane(rw-2, h-2)
	right := m.box(title, lines, rw, h, m.focus == paneDetail || !m.listShown())
	if left == nil {
		return right
	}
	out := make([]string, h)
	for i := range out {
		out[i] = left[i] + right[i]
	}
	return out
}

// listPane draws the table list.
func (m *Model) listPane(w, h int) []string {
	iw := w - 2
	rows := m.visibleRows()
	var lines []string
	switch {
	case m.filtering:
		lines = append(lines, " / "+m.filter+m.st.paint(m.st.hl, " "))
	case m.filter != "":
		lines = append(lines, m.st.paint(m.st.accent, " / "+m.filter))
	default:
		lines = append(lines, m.st.paint(m.st.dim, " / filter"))
	}
	lines = append(lines, "")
	rh := m.listRowsHeight()
	focused := m.focus == paneList
	for i := m.listTop; i < len(rows) && i < m.listTop+rh; i++ {
		lines = append(lines, " "+m.listLine(rows[i], i == m.cursor, focused, iw-1))
	}
	for len(lines) < h-3 {
		lines = append(lines, "")
	}
	note := ""
	switch {
	case m.total() == 0:
		note = "No tables."
	case len(rows) == 0:
		note = "No table matches."
	case !m.hasFKs():
		note = "No foreign keys."
	}
	lines = append(lines, m.st.paint(m.st.dim, " "+note))
	title := fmt.Sprintf("Tables %d", m.total())
	n := 0
	for _, r := range rows {
		if r.selectable() {
			n++
		}
	}
	if m.filter != "" {
		title = fmt.Sprintf("Tables %d/%d", n, m.total())
	}
	if top, end := m.listTop, min(m.listTop+rh, len(rows)); top > 0 || end < len(rows) {
		// Some tables are out of view: tell which, as the detail pane does.
		first, last := 0, 0
		for i, r := range rows {
			if !r.selectable() {
				continue
			}
			if i < top {
				first++
			}
			if i < end {
				last++
			}
		}
		title = fmt.Sprintf("Tables\t%d-%d/%d", first+1, last, n)
	}
	return m.box(title, lines, w, h, focused)
}

func (m *Model) hasFKs() bool {
	for _, t := range m.s.Tables {
		if len(t.ForeignKeys) > 0 {
			return true
		}
	}
	return false
}

// listLine draws one row of the list in iw cells.
func (m *Model) listLine(r row, selected, focused bool, iw int) string {
	if !r.selectable() {
		return m.st.paint(m.st.bold, m.g.open+" "+r.header)
	}
	mark := "  "
	if selected {
		mark = m.g.cursor + " "
	}
	name := render.Label(m.s, r.e.t)
	if r.e.t.Kind != schema.KindView && r.e.t.Kind != schema.KindMaterializedView && r.e.t.Schema != "" &&
		name == r.e.t.Schema+"."+r.e.t.Name {
		name = r.e.t.Name // under its schema header
	}
	cw := iw - 3 // after the mark, less one space at the right edge
	right := m.marks(r.e, ansi.StringWidth(name), cw)
	room := cw - ansi.StringWidth(right) - 1
	name = ansi.Truncate(name, max(room, 1), m.g.Ellipsis)
	gap := max(cw-ansi.StringWidth(name)-ansi.StringWidth(right), 1)
	rs := right
	switch {
	case r.e.t.Kind == schema.KindView || r.e.t.Kind == schema.KindMaterializedView:
		rs = m.st.paint(m.st.view, right)
	default:
		rs = m.st.paint(m.st.dim, right)
	}
	line := mark + name + strings.Repeat(" ", gap) + rs
	if selected && focused {
		// Reverse video needs one style over the whole line.
		line = m.st.paint(m.st.hl, ansi.Strip(line)+strings.Repeat(" ", max(iw-ansi.StringWidth(ansi.Strip(line)), 0)))
	}
	return line
}

func (m *Model) menuBox() []string {
	var lines []string
	for i, c := range m.commands() {
		mark := "  "
		if i == m.menu {
			mark = m.g.cursor + " "
		}
		l := mark + m.fit(c.label, 32) + m.st.paint(m.st.dim, c.key)
		if i == m.menu {
			l = m.st.paint(m.st.hl, ansi.Strip(l))
		}
		lines = append(lines, l)
	}
	return m.popup("Commands", lines)
}

// hint is one footer entry. A hint with a higher drop value goes first
// when the line is too narrow.
type hint struct {
	key, what string
	drop      int
}

// footer lists only the keys that work now. The last hints, help and
// quit, stay; the others drop from the least useful.
func (m *Model) footer() string {
	var hs, tail []hint
	has := m.focused() != nil
	switch {
	case m.overlay == overlayHelp:
		hs = []hint{{"j/k", "scroll", 0}, {"/", "search", 0}, {"esc", "close", 0}}
	case m.overlay == overlayMenu:
		hs = []hint{{"j/k", "move", 0}, {"enter", "run", 0}, {"esc", "close", 0}}
	case m.filtering:
		hs = []hint{{"type", "filter", 0}, {"up/down", "move", 0}, {"enter", "keep", 0}, {"esc", "clear", 0}}
	case m.cv.jumping:
		q := "/ " + m.cv.jump + "_"
		hs = []hint{{q, "", 0}}
		if m.cv.jump != "" && m.layout().Match(m.cv.jump) == "" {
			hs[0].what = "no match"
		}
		hs = append(hs, hint{"enter", "keep", 0}, hint{"esc", "cancel", 0})
	case m.cv.on:
		hs = m.canvasHints(has)
		if m.canPick {
			hs = append(hs, hint{"ctrl+o", "connections", 7})
		}
		hs = append(hs, hint{"space", "menu", 4})
		tail = []hint{{"?", "help", 0}}
	default:
		hs, tail = m.tableHints(has)
	}
	return m.fitHints(hs, tail)
}

// tableHints are the hints of the table view. In the delete impact the
// tail has no quit: q closes the impact there.
func (m *Model) tableHints(has bool) (hs, tail []hint) {
	if m.focus == paneList {
		if has {
			hs = append(hs, hint{"j/k", "move", 1})
			switch m.mode {
			case modeDiagram:
				hs = append(hs, hint{"d", "diagram", 1})
			case modeDetail:
				hs = append(hs, hint{"d", "detail", 1})
			default:
				hs = append(hs, hint{"d", "impact", 1})
			}
		}
	} else {
		if m.diagramFocused() {
			hs = append(hs, hint{"h/j/k/l", "select", 1})
			if m.sel.Side != diagram.NoSide {
				hs = append(hs, hint{"enter", "go to", 1})
			}
		} else if m.canScroll() {
			hs = append(hs, hint{"j/k", "scroll", 1})
		}
		if m.listShown() && m.total() > 0 {
			hs = append(hs, hint{"t", "tables", 1})
		}
	}
	// One esc hint: what esc does now.
	switch {
	case m.mode == modeImpact:
		hs = append(hs, hint{"esc", "close", 1})
	case m.filter != "":
		hs = append(hs, hint{"esc", "clear", 1})
	case len(m.trail) > 0:
		hs = append(hs, hint{"esc", "back", 1})
	}
	if m.total() > 0 {
		hs = append(hs, hint{"/", "filter", 3})
	}
	if has && m.mode != modeImpact {
		hs = append(hs, hint{"x", "impact", 2})
	}
	if has && m.mode == modeDetail {
		hs = append(hs, hint{"c", "diagram", 3})
	} else if has && m.mode == modeDiagram {
		hs = append(hs, hint{"c", "detail", 3})
	}
	if m.listShown() {
		hs = append(hs, hint{"[", "hide list", 6})
	} else if m.total() > 0 {
		hs = append(hs, hint{"[", "show list", 6})
	}
	if m.total() > 0 {
		hs = append(hs, hint{"v", "canvas", 5})
	}
	if m.canPick {
		hs = append(hs, hint{"ctrl+o", "connections", 7})
	}
	hs = append(hs, hint{"space", "menu", 4})
	tail = []hint{{"?", "help", 0}}
	if m.mode != modeImpact {
		tail = append(tail, hint{"q", "quit", 0})
	}
	return hs, tail
}

// fitHints draws the hints in one line of the screen width. It drops
// hints from hs, the highest drop value first and the last of equals
// first, until the line fits. The tail stays.
func (m *Model) fitHints(hs, tail []hint) string {
	width := func(all []hint) int {
		w := 1
		for i, h := range all {
			if i > 0 {
				w += 2
			}
			w += ansi.StringWidth(h.key) + 1 + ansi.StringWidth(h.what)
		}
		return w
	}
	all := func() []hint { return append(append([]hint(nil), hs...), tail...) }
	for width(all()) > m.w && len(hs) > 0 {
		drop := 0
		for i, h := range hs {
			if h.drop >= hs[drop].drop {
				drop = i
			}
		}
		hs = append(hs[:drop:drop], hs[drop+1:]...)
	}
	out := " "
	for i, h := range all() {
		if i > 0 {
			out += "  "
		}
		out += m.st.paint(m.st.bold, h.key) + " " + m.st.paint(m.st.dim, h.what)
	}
	return ansi.Truncate(out, m.w, "")
}

// canvasHints are the hints of the canvas screen: the keys of the pane
// that has the keyboard.
func (m *Model) canvasHints(has bool) []hint {
	var hs []hint
	switch m.focus {
	case paneList:
		hs = []hint{{"j/k", "move", 1}, {"enter", "canvas", 1}, {"/", "filter", 2}}
	case paneNeigh:
		hs = []hint{{"j/k", "move", 1}, {"enter", "focus", 1}, {"/", "filter", 2}}
	default:
		if has {
			hs = []hint{{"h/j/k/l", "move", 1}, {"H/J/K/L", "pan", 1}, {"0", "centre", 2}, {"/", "jump", 2},
				{"enter", "open", 1}, {"x", "impact", 2}, {"c", "detail", 3}}
		}
	}
	if m.listShown() {
		hs = append(hs, hint{"tab", "pane", 1})
	} else if m.total() > 0 {
		hs = append(hs, hint{"t", "tables", 1})
	}
	hs = append(hs, hint{"esc", "back", 1})
	return hs
}
