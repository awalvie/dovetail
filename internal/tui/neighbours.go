package tui

import (
	"fmt"

	"github.com/awalvie/dovetail/internal/canvas"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/x/ansi"
)

// nbState is the cursor of the Neighbours box.
type nbState struct {
	of       schema.TableID // the table that the rows belong to
	cur, top int
}

// canvasFocus is the table that the canvas shows. A filter can leave
// the list with no row; the canvas then keeps its last table.
func (m *Model) canvasFocus() *schema.Table {
	if t := m.focused(); t != nil {
		return t
	}
	return m.s.Tables[m.cv.sync.id]
}

// neighbours lists the edges of the canvas table. The cursor starts
// again at the top when the table changes.
func (m *Model) neighbours() []canvas.Neighbour {
	t := m.canvasFocus()
	if t == nil {
		return nil
	}
	if m.nb.of != t.ID {
		m.nb = nbState{of: t.ID}
	}
	return m.layout().Neighbours(t.ID)
}

// nbHeight is the outer height of the Neighbours box: up to 40% of the
// pane, at least 3 rows inside. It is 0 outside the canvas.
func (m *Model) nbHeight() int {
	if !m.cv.on {
		return 0
	}
	h := m.bodyHeight()
	return min(max(len(m.neighbours())+2, 5), max(h*2/5, 5))
}

// nbRows is the number of neighbour rows that fit in the box.
func (m *Model) nbRows() int { return m.nbHeight() - 2 }

// fitNb scrolls the box so that the cursor row shows.
func (m *Model) fitNb() {
	n, h := len(m.neighbours()), m.nbRows()
	m.nb.cur = max(min(m.nb.cur, n-1), 0)
	if m.nb.cur < m.nb.top {
		m.nb.top = m.nb.cur
	}
	if m.nb.cur >= m.nb.top+h {
		m.nb.top = m.nb.cur - h + 1
	}
	m.nb.top = max(min(m.nb.top, n-h), 0)
}

func (m *Model) nbMove(n int) {
	m.neighbours()
	m.nb.cur += n
	m.fitNb()
}

// relMark is the arrow of a neighbour row.
func (m *Model) relMark(r canvas.Rel) string {
	if !m.g.unicode {
		return [...]string{"^", "o", "v"}[r]
	}
	return [...]string{"↑", "↻", "↓"}[r]
}

// leftPane is the Tables list over the Neighbours box.
func (m *Model) leftPane(w, h int) []string {
	nb := m.nbHeight()
	return append(m.listPane(w, h-nb), m.nbPane(w, nb)...)
}

// nbPane draws the Neighbours box in w x h cells.
func (m *Model) nbPane(w, h int) []string {
	rows := m.neighbours()
	m.fitNb()
	iw := w - 2
	var lines []string
	if len(rows) == 0 {
		lines = append(lines, " "+m.st.paint(m.st.dim, "No neighbours."))
	}
	focused := m.focus == paneNeigh
	for i := m.nb.top; i < len(rows) && i < m.nb.top+h-2; i++ {
		lines = append(lines, m.nbLine(rows[i], i == m.nb.cur, focused, iw-1))
	}
	title := "Neighbours"
	legend := m.relMark(canvas.Parent) + " parent " + m.relMark(canvas.Child) + " child"
	switch {
	case len(rows) > h-2:
		title += fmt.Sprintf("\t%d-%d/%d", m.nb.top+1, min(m.nb.top+h-2, len(rows)), len(rows))
	case ansi.StringWidth(title)+ansi.StringWidth(legend)+6 <= w:
		title += "\t" + legend
	}
	return m.box(title, lines, w, h, focused)
}

// nbLine draws one neighbour in iw cells.
func (m *Model) nbLine(n canvas.Neighbour, selected, focused bool, iw int) string {
	mark := "  "
	if selected && focused {
		mark = m.g.cursor + " "
	}
	right := ""
	if n.N > 1 {
		right = fmt.Sprintf("%s%d", m.g.Times, n.N)
	}
	cw := iw - 5 // after the mark and arrow, less one space at the right edge
	room := cw - ansi.StringWidth(right) - 1
	name := ansi.Truncate(n.Name, max(room, 1), m.g.Ellipsis)
	gap := max(cw-ansi.StringWidth(name)-ansi.StringWidth(right), 1)
	line := " " + mark + m.relMark(n.Rel) + " " + name + spaces(gap) + right
	if selected && focused {
		p := ansi.Strip(line)
		return m.st.paint(m.st.hl, p+spaces(max(iw+1-ansi.StringWidth(p), 0)))
	}
	return line
}

func spaces(n int) string {
	b := make([]byte, max(n, 0))
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// neighKey does the keys of the Neighbours box.
func (m *Model) neighKey(k string) bool {
	switch k {
	case "j", "down":
		m.nbMove(1)
	case "k", "up":
		m.nbMove(-1)
	case "g", "home":
		m.nbMove(-1 << 30)
	case "G", "end":
		m.nbMove(1 << 30)
	case "pgdown":
		m.nbMove(max(m.nbRows()-1, 1))
	case "pgup":
		m.nbMove(-max(m.nbRows()-1, 1))
	case "enter", "l", "right":
		m.nbOpen()
	case "/":
		m.focus, m.filtering = paneList, true
	default:
		return false
	}
	return true
}

// nbOpen focuses the table of the cursor row on the canvas.
func (m *Model) nbOpen() {
	rows := m.neighbours()
	if m.nb.cur >= 0 && m.nb.cur < len(rows) {
		prev := m.canvasFocus()
		m.setFocus(rows[m.nb.cur].ID)
		if now := m.focused(); prev != nil && now != nil && now.ID != prev.ID {
			m.pushTrail(prev.ID)
		}
	}
	m.focusCanvas()
}

// canvasListKey does the keys of the Tables list on the canvas screen.
func (m *Model) canvasListKey(k string) bool {
	switch k {
	case "j", "down":
		m.moveCursor(1)
	case "k", "up":
		m.moveCursor(-1)
	case "g", "home":
		m.cursorEdge(false)
	case "G", "end":
		m.cursorEdge(true)
	case "pgdown":
		m.moveCursor(max(m.listRowsHeight()-1, 1))
	case "pgup":
		m.moveCursor(-max(m.listRowsHeight()-1, 1))
	case "enter", "l", "right":
		m.focusCanvas()
	case "/":
		m.filtering = true
	default:
		return false
	}
	return true
}

// focusCanvas gives the keyboard to the canvas. A list that takes the
// whole screen closes.
func (m *Model) focusCanvas() {
	m.focus = paneDetail
	if m.listOnly() {
		m.listToggled = !m.listToggled
	}
	m.panToFocus()
}

// cyclePane moves the keyboard Tables, Neighbours, Canvas, Tables.
func (m *Model) cyclePane() {
	if !m.listShown() {
		return
	}
	switch m.focus {
	case paneList:
		m.focus = paneNeigh
	case paneNeigh:
		m.focus = paneDetail
		if m.listOnly() {
			m.focus = paneList
		}
	default:
		m.focus = paneList
	}
}

// leftMouse does a wheel turn or a click in the left pane of the canvas
// screen. y is the screen row.
func (m *Model) leftMouse(wheel int, click bool, y int) {
	top := m.bodyHeight() - m.nbHeight() + 1 // first row of the Neighbours box
	switch {
	case !click && y >= top:
		m.nbMove(wheel)
	case !click:
		m.moveCursor(wheel)
	case y >= top:
		i := m.nb.top + y - top - 1
		if y-top-1 >= 0 && y-top-1 < m.nbRows() && i < len(m.neighbours()) {
			m.nb.cur, m.focus = i, paneNeigh
		}
	default:
		if m.pickRow(y) {
			m.focus = paneList
		}
	}
}
