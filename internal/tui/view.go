package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/awalvie/dovetail/internal/diagram"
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
	bold, dim, accent, hub, view, hl lipgloss.Style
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

// glyphs are the drawing characters. They fall back to ASCII without
// colour, because then the focus and selection marks must carry the look.
type glyphs struct {
	hub, times, cursor, open, ellipsis string
	box                                [2]boxChars // light, heavy
}

type boxChars struct{ tl, tr, bl, br, h, v string }

func newGlyphs(unicode bool) glyphs {
	if unicode {
		return glyphs{"◆", "×", "▶", "▾", "…", [2]boxChars{
			{"┌", "┐", "└", "┘", "─", "│"},
			{"┏", "┓", "┗", "┛", "━", "┃"},
		}}
	}
	return glyphs{"*", "x", ">", "v", "~", [2]boxChars{
		{"+", "+", "+", "+", "-", "|"},
		{"#", "#", "#", "#", "=", "#"},
	}}
}

// fit cuts a line to w cells, or pads it with spaces to w cells.
func (m *Model) fit(s string, w int) string {
	if ansi.StringWidth(s) > w {
		return ansi.Truncate(s, w, m.g.ellipsis)
	}
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

// box draws a pane with a title in its top border. Lines are cut or
// padded to the inside. A focused pane has a heavy border.
func (m *Model) box(title string, lines []string, w, h int, focused bool) []string {
	bc := m.g.box[0]
	paint := func(s string) string { return m.st.paint(m.st.dim, s) }
	if focused {
		bc = m.g.box[1]
		paint = func(s string) string { return m.st.paint(m.st.accent, s) }
	}
	iw := w - 2
	t := " " + title + " "
	if ansi.StringWidth(t) > iw-2 {
		t = ansi.Truncate(t, max(iw-2, 0), m.g.ellipsis)
	}
	fill := max(iw-1-ansi.StringWidth(t), 0)
	out := []string{paint(bc.tl+bc.h) + m.st.paint(m.st.bold, t) + paint(strings.Repeat(bc.h, fill)+bc.tr)}
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, paint(bc.v)+m.fit(l, iw)+paint(bc.v))
	}
	return append(out, paint(bc.bl+strings.Repeat(bc.h, iw)+bc.br))
}

// bodyHeight is the height of the panes: the screen less the title bar
// and the footer.
func (m *Model) bodyHeight() int { return m.h - 2 }

// listRowsHeight is the number of table rows that fit in the list pane.
func (m *Model) listRowsHeight() int {
	// Borders, the filter line, a blank line and the note line.
	return m.bodyHeight() - 2 - 2 - 1
}

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.screen())
	v.AltScreen = true
	return v
}

func (m *Model) screen() string {
	if m.tooSmall() {
		return fmt.Sprintf("Terminal too small: dovetail needs %dx%d and this is %dx%d.",
			minW, minH, m.w, m.h)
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

func (g glyphs) hubMarkOne() string {
	if g.hub == "◆" {
		return "┼"
	}
	return "+"
}

func (g glyphs) hubMarkMany() string {
	if g.hub == "◆" {
		return "▼"
	}
	return "v"
}

func (g glyphs) hubSep() string {
	if g.hub == "◆" {
		return "·"
	}
	return "-"
}

// body draws the list and the right pane side by side.
func (m *Model) body() []string {
	h := m.bodyHeight()
	rw := m.w
	var left []string
	if m.listShown() {
		rw -= listWidth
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
		lines = append(lines, "/ "+m.filter+m.st.paint(m.st.hl, " "))
	case m.filter != "":
		lines = append(lines, m.st.paint(m.st.accent, "/ "+m.filter))
	default:
		lines = append(lines, m.st.paint(m.st.dim, "/ filter"))
	}
	lines = append(lines, "")
	rh := m.listRowsHeight()
	focused := m.focus == paneList
	for i := m.listTop; i < len(rows) && i < m.listTop+rh; i++ {
		lines = append(lines, m.listLine(rows[i], i == m.cursor, focused, iw))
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
	default:
		note = m.g.hub + "N = hub table"
	}
	lines = append(lines, m.st.paint(m.st.dim, note))
	title := fmt.Sprintf("Tables %d", m.total())
	if m.filter != "" {
		n := 0
		for _, r := range rows {
			if r.selectable() {
				n++
			}
		}
		title = fmt.Sprintf("Tables %d/%d", n, m.total())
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
	right := m.marks(r.e)
	room := iw - 2 - ansi.StringWidth(right) - 1
	name = ansi.Truncate(name, max(room, 1), m.g.ellipsis)
	gap := max(iw-2-ansi.StringWidth(name)-ansi.StringWidth(right), 1)
	rs := right
	switch {
	case r.e.t.Kind == schema.KindView || r.e.t.Kind == schema.KindMaterializedView:
		rs = m.st.paint(m.st.view, right)
	case r.e.hub > 0:
		rs = m.st.paint(m.st.hub, right)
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

// over draws box lines on top of the body, centred.
func (m *Model) over(body, box []string) []string {
	bw := ansi.StringWidth(box[0])
	x := max((m.w-bw)/2, 0)
	y := max((len(body)-len(box))/2, 0)
	out := append([]string(nil), body...)
	for i, l := range box {
		if y+i >= len(out) {
			break
		}
		base := out[y+i]
		out[y+i] = m.fit(ansi.Truncate(base, x, ""), x) + l + ansi.TruncateLeft(base, x+bw, "")
	}
	return out
}

func (m *Model) helpBox() []string {
	k := func(key, what string) string { return m.fit(m.st.paint(m.st.bold, key), 10) + what }
	lines := []string{k("t / d", "focus the table list / the diagram")}
	if m.cv.on {
		lines = []string{k("tab", "back to the table view")}
		lines = append(lines, "", m.st.paint(m.st.bold, "Canvas"),
			k("h/j/k/l", "focus the nearest table"), k("/", "jump to a table by name"),
			k("enter", "open the table view"),
			k(m.g.hubMarkOne(), "parent end of an edge"), k(m.g.hubMarkMany(), "child end of an edge"))
	} else if m.focus == paneList {
		lines = append(lines, "", m.st.paint(m.st.bold, "Table list"),
			k("j / k", "move down / up"), k("g / G", "first / last table"),
			k("/", "filter by name"), k("esc", "clear the filter"))
	} else if m.mode == modeDiagram {
		lines = append(lines, "", m.st.paint(m.st.bold, "Diagram"),
			k("h/j/k/l", "select a neighbour"), k("enter", "go to the selected one"),
			k("backspace", "go back"), k("g / G", "top / bottom"))
	} else {
		lines = append(lines, "", m.st.paint(m.st.bold, "Detail pane"),
			k("j / k", "scroll down / up"), k("g / G", "top / bottom"))
	}
	lines = append(lines, "", m.st.paint(m.st.bold, "Everywhere"),
		k("x", "delete impact; esc closes it"), k("c", "swap detail mode and diagram"), k("[", "show or hide the table list"),
		k("tab", "table view / canvas"),
		k("space", "command menu"), k("?", "this help"), k("q", "quit"), "",
		m.st.paint(m.st.dim, "esc closes this help"))
	return m.popup("Keys", lines)
}

func (m *Model) menuBox() []string {
	var lines []string
	for i, c := range commands() {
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

// popup frames lines in a heavy box sized to fit them.
func (m *Model) popup(title string, lines []string) []string {
	w := ansi.StringWidth(title) + 6
	for _, l := range lines {
		w = max(w, ansi.StringWidth(l)+4)
	}
	w = min(w, m.w-2)
	padded := make([]string, len(lines))
	for i, l := range lines {
		padded[i] = " " + l
	}
	return m.box(title, padded, w, len(lines)+2, true)
}

// footer lists only the keys that work now.
func (m *Model) footer() string {
	type hint struct{ key, what string }
	var hs []hint
	switch {
	case m.overlay == overlayHelp:
		hs = []hint{{"esc", "close"}}
	case m.overlay == overlayMenu:
		hs = []hint{{"j/k", "move"}, {"enter", "run"}, {"esc", "close"}}
	case m.filtering:
		hs = []hint{{"type", "filter"}, {"up/down", "move"}, {"enter", "keep"}, {"esc", "clear"}}
	case m.cv.jumping:
		hs = []hint{{"type", "jump"}, {"enter", "keep"}, {"esc", "cancel"}}
	case m.cv.on:
		hs = []hint{{"h/j/k/l", "move"}, {"/", "jump"}, {"enter", "open"}, {"tab", "table view"},
			{"space", "menu"}, {"?", "help"}, {"q", "quit"}}
	default:
		if m.focus == paneList {
			hs = append(hs, hint{"j/k", "move"})
			switch m.mode {
			case modeDiagram:
				hs = append(hs, hint{"d", "diagram"})
			case modeDetail:
				hs = append(hs, hint{"d", "detail"})
			default:
				hs = append(hs, hint{"d", "impact"})
			}
		} else {
			if m.diagramFocused() {
				hs = append(hs, hint{"h/j/k/l", "select"})
				if m.sel.Side != diagram.NoSide {
					hs = append(hs, hint{"enter", "go to"})
				}
			} else if m.canScroll() {
				hs = append(hs, hint{"j/k", "scroll"})
			}
			if m.listShown() {
				hs = append(hs, hint{"t", "tables"})
			}
		}
		if len(m.trail) > 0 {
			hs = append(hs, hint{"backspace", "back"})
		}
		hs = append(hs, hint{"/", "filter"})
		if m.filter != "" {
			hs = append(hs, hint{"esc", "clear"})
		}
		if m.mode == modeImpact {
			hs = append(hs, hint{"esc", "close"})
		} else {
			hs = append(hs, hint{"x", "impact"})
		}
		if m.mode == modeDetail {
			hs = append(hs, hint{"c", "diagram"})
		} else if m.mode == modeDiagram {
			hs = append(hs, hint{"c", "detail"})
		}
		if m.listShown() {
			hs = append(hs, hint{"[", "hide list"})
		} else {
			hs = append(hs, hint{"[", "show list"})
		}
		hs = append(hs, hint{"tab", "canvas"}, hint{"space", "menu"}, hint{"?", "help"}, hint{"q", "quit"})
	}
	out, used := " ", 1
	for i, h := range hs {
		s := m.st.paint(m.st.bold, h.key) + " " + m.st.paint(m.st.dim, h.what)
		w := ansi.StringWidth(h.key) + 1 + ansi.StringWidth(h.what)
		if i > 0 {
			w += 2
			s = "  " + s
		}
		if used+w > m.w {
			break
		}
		out, used = out+s, used+w
	}
	return out
}
