package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// helpState is the scroll and the search of the help popup.
type helpState struct {
	top       int    // first content line that shows
	query     string // the search text
	searching bool   // true while you type the search
}

// helpItem is one line of a help section: a key and what it does, or,
// with no key, a subsection title.
type helpItem struct{ key, what string }

type helpSection struct {
	title string
	items []helpItem
}

const (
	helpMaxW = 82 // outer width of the popup on a wide screen
	helpKeyW = 14 // width of the key column
	helpRule = 62 // longest divider under a section title
)

func (m *Model) openHelp() {
	m.overlay, m.hp = overlayHelp, helpState{}
}

// helpSections lists the keys of the current view. The section of the
// pane that has the keyboard comes first.
func (m *Model) helpSections() []helpSection {
	b := func(key, what string) helpItem { return helpItem{key, what} }
	global := helpSection{"GLOBAL", []helpItem{
		b("<esc>", "Back: close, clear, leave"),
		b("<backspace>", "Same as <esc>"),
		b("<tab>", "Next pane"),
		b("v", "Switch table view / canvas"),
		b("<space>", "Command menu"),
	}}
	if m.canPick {
		global.items = append(global.items, b("<ctrl+o>", "Back to the connections"))
	}
	global.items = append(global.items, b("?", "Show this help"), b("q", "Quit (top level)"))

	mouse := helpSection{"MOUSE", []helpItem{
		b("wheel", "Move in a list, pan the canvas"),
		b("click", "Select a row, focus a table"),
		b("drag", "Pan the canvas"),
	}}
	marks := helpSection{"MARKS", []helpItem{
		b("?", "Nullable column or key"),
		b("uniq", "Unique column"),
		b("1:1", "One-to-one key"),
		b(m.selfMark(), "Table refers to itself"),
		b("16", "Child count of a hub table"),
	}}
	if m.cv.on {
		marks.items = append(marks.items,
			b(m.g.Times+"2", "Two foreign keys on one edge"),
			b("+N "+m.arrows()[1], "Edges of the focus out of view"))
	}
	marks.items = append(marks.items, helpItem{what: "On delete of a parent row"},
		b("removes", "The child rows go too"),
		b("nulls", "The key becomes NULL"),
		b("sets default", "The key becomes its default"),
		b("blocks", "The delete fails while child rows exist"))

	var here, rest []helpSection
	if m.cv.on {
		left := helpSection{"TABLES AND NEIGHBOURS", []helpItem{
			b("j / k", "Move down / up"),
			b("<enter> / l", "Focus the table on the canvas"),
			b("/", "Filter the list (the canvas stays)"),
		}}
		canvas := helpSection{"CANVAS", []helpItem{
			b("h j k l", "Focus the nearest linked table"),
			b("H J K L", "Pan half a screen"),
			b("0", "Centre on the focused table"),
			b("/", "Jump to a table by name"),
			b("<enter>", "Open the table view"),
			b("t", "Focus the table list"),
			b("x", "Delete impact"),
			b("c", "Detail of the table"),
		}}
		here, rest = []helpSection{canvas}, []helpSection{left}
		if m.focus == paneList || m.focus == paneNeigh {
			here, rest = rest, here
		}
	} else {
		list := helpSection{"TABLE LIST", []helpItem{
			b("j / k", "Move down / up"),
			b("g / G", "First / last table"),
			b("<enter> / l", "Focus the diagram"),
			b("/", "Filter by name"),
			b("<esc>", "Clear the filter"),
		}}
		diag := helpSection{"DIAGRAM", []helpItem{
			b("h j k l", "Select a neighbour"),
			b("<enter>", "Go to the selected table"),
			b("h", "Go to the list (no parent)"),
			b("<esc>", "Go back along the path"),
			b("g / G", "Top / bottom"),
		}}
		detail := helpSection{"DETAIL PANE", []helpItem{
			b("j / k", "Scroll down / up"),
			b("g / G", "Top / bottom"),
		}}
		view := helpSection{"TABLE VIEW", []helpItem{
			b("t", "Focus the table list"),
			b("d", "Focus the diagram"),
			b("x", "Delete impact"),
			b("c", "Swap detail mode and diagram"),
			b("[", "Show or hide the table list"),
		}}
		switch {
		case m.focus == paneList:
			here, rest = []helpSection{list}, []helpSection{view, diag, detail}
		case m.mode == modeDiagram:
			here, rest = []helpSection{diag}, []helpSection{view, list, detail}
		default:
			here, rest = []helpSection{detail}, []helpSection{view, list, diag}
		}
	}
	out := append(here, global)
	return append(append(out, rest...), mouse, marks)
}

// match reports whether an item contains the search text.
func (it helpItem) match(q string) bool {
	q = strings.ToLower(q)
	return strings.Contains(strings.ToLower(it.key), q) || strings.Contains(strings.ToLower(it.what), q)
}

// filtered keeps the items that match q. A subsection title stays only
// when an item under it matches.
func (s helpSection) filtered(q string) []helpItem {
	if q == "" {
		return s.items
	}
	var out []helpItem
	sub := -1
	for i, it := range s.items {
		switch {
		case it.key == "":
			sub = i
		case it.match(q):
			if sub >= 0 {
				out, sub = append(out, s.items[sub]), -1
			}
			out = append(out, it)
		}
	}
	return out
}

// helpLines draws the content of the popup, iw cells wide.
func (m *Model) helpLines(iw int) []string {
	rule := strings.Repeat(m.g.Light.H, max(min(helpRule, iw-4), 1))
	var out []string
	if m.hp.searching || m.hp.query != "" {
		n := 0
		for _, s := range m.helpSections() {
			for _, it := range s.filtered(m.hp.query) {
				if it.key != "" {
					n++
				}
			}
		}
		cur := ""
		if m.hp.searching {
			cur = m.st.paint(m.st.hl, " ")
		}
		es := "es"
		if n == 1 {
			es = ""
		}
		out = append(out, m.st.paint(m.st.accent, "/")+" "+m.hp.query+cur+
			m.st.paint(m.st.dim, fmt.Sprintf("  (%d match%s)", n, es)), "")
	}
	shown := 0
	for _, s := range m.helpSections() {
		items := s.filtered(m.hp.query)
		if len(items) == 0 {
			continue
		}
		if shown > 0 {
			out = append(out, "")
		}
		shown++
		out = append(out, m.st.paint(m.st.accent, s.title), m.st.paint(m.st.dim, rule))
		for _, it := range items {
			if it.key == "" {
				out = append(out, "  "+m.st.paint(m.st.bold, it.what))
				continue
			}
			out = append(out, "    "+m.st.paint(m.st.key, m.fit(it.key, helpKeyW))+" "+
				m.st.paint(m.st.dim, "-")+" "+it.what)
		}
	}
	if shown == 0 {
		out = append(out, m.st.paint(m.st.dim, fmt.Sprintf("No keys match %q.", m.hp.query)))
	}
	return out
}

// helpSize is the outer width and the number of content rows of the
// popup: at most 82 wide and 85% of the body high.
func (m *Model) helpSize() (w, rows int) {
	w = min(helpMaxW, m.w-4)
	all := len(m.helpLines(w - 6))
	rows = min(all, m.bodyHeight()*85/100-4)
	return w, max(rows, 1)
}

// fitHelp keeps the scroll inside the content.
func (m *Model) fitHelp() {
	w, rows := m.helpSize()
	n := len(m.helpLines(w - 6))
	m.hp.top = max(min(m.hp.top, n-rows), 0)
}

// helpBox draws the popup: a round frame, the title and the scroll in
// the top border, the keys of the popup in the bottom border.
func (m *Model) helpBox() []string {
	w, rows := m.helpSize()
	m.fitHelp()
	iw := w - 2
	all := m.helpLines(iw - 4)
	end := min(m.hp.top+rows, len(all))

	bc := m.g.Round
	paint := func(s string) string { return m.st.paint(m.st.accent, s) }
	pos := ""
	if len(all) > rows {
		pos = fmt.Sprintf(" %d-%d/%d ", m.hp.top+1, end, len(all))
	}
	title := " Keyboard Shortcuts "
	fill := max(iw-1-ansi.StringWidth(title)-ansi.StringWidth(pos)-1, 0)
	top := paint(bc.TL+bc.H) + m.st.paint(m.st.bold, title) + paint(strings.Repeat(bc.H, fill)) +
		m.st.paint(m.st.dim, pos) + paint(bc.H+bc.TR)

	hint := " / search · <esc> close "
	switch {
	case m.hp.searching:
		hint = " type to filter · <esc> cancel "
	case m.hp.query != "":
		hint = " / edit · <esc> clear "
	}
	if ansi.StringWidth(hint)+4 > iw {
		hint = ""
	}
	fill = max(iw-ansi.StringWidth(hint)-2, 0)
	bottom := paint(bc.BL+strings.Repeat(bc.H, fill)) + m.st.paint(m.st.dim, hint) + paint(bc.H+bc.H+bc.BR)

	out := []string{top}
	line := func(s string) { out = append(out, paint(bc.V)+m.fit("  "+s, iw)+paint(bc.V)) }
	line("")
	for _, l := range all[m.hp.top:end] {
		line(l)
	}
	line("")
	return append(out, bottom)
}

// helpKey does a key while the help shows. While you type a search,
// printable keys go to the search text.
func (m *Model) helpKey(msg tea.KeyPressMsg) {
	k := msg.String()
	if m.hp.searching {
		switch k {
		case "esc", "enter":
			m.hp.searching = false
		case "backspace":
			if r := []rune(m.hp.query); len(r) > 0 {
				m.hp.query = string(r[:len(r)-1])
			}
		default:
			if t := msg.Text; t != "" {
				m.hp.query += t
			}
		}
		m.hp.top = 0
		return
	}
	_, rows := m.helpSize()
	switch k {
	case "esc", "backspace":
		if m.hp.query != "" {
			m.hp = helpState{}
			return
		}
		m.overlay = overlayNone
	case "?", "q", "enter":
		m.overlay = overlayNone
	case "/":
		m.hp.searching = true
		m.hp.top = 0
	case "j", "down":
		m.hp.top++
	case "k", "up":
		m.hp.top--
	case "pgdown", "space":
		m.hp.top += max(rows-1, 1)
	case "pgup":
		m.hp.top -= max(rows-1, 1)
	case "g", "home":
		m.hp.top = 0
	case "G", "end":
		m.hp.top = 1 << 30
	}
	m.fitHelp()
}

// helpWheel scrolls the help with the mouse wheel.
func (m *Model) helpWheel(n int) {
	m.hp.top += n
	m.fitHelp()
}
