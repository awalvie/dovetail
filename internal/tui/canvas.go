package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/canvas"
	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/x/ansi"
)

// canvasState is what the canvas keeps between keys: the layout, the
// pan, and the jump box. The focused table is the cursor of the list.
type canvasState struct {
	on      bool
	pan     struct{ x, y int }
	panned  bool // the viewport has been set once
	jumping bool
	jump    string
	from    schema.TableID // the focus before the jump began
	last    struct {       // the last focus move, so the opposite key undoes it
		from, to schema.TableID
		dir      canvas.Dir
	}
	drag struct { // a mouse drag in progress
		on, moved        bool
		x, y, panX, panY int
	}
	sync struct { // what the pan was last fitted to
		id   schema.TableID
		w, h int
	}
	layout *canvas.Canvas
	drawn  map[schema.TableID][]string // painted rows per focused table
}

func (m *Model) layout() *canvas.Canvas {
	if m.cv.layout == nil {
		m.cv.layout = canvas.Layout(m.s)
		m.cv.drawn = map[schema.TableID][]string{}
	}
	return m.cv.layout
}

// viewport is the size of the canvas inside its border.
func (m *Model) viewport() (int, int) { return m.rightWidth() - 2, m.bodyHeight() - 2 }

// syncCanvas makes the canvas follow the list cursor, and fit a new size.
func (m *Model) syncCanvas() {
	if !m.cv.on || m.tooSmall() {
		return
	}
	if t := m.focused(); t != nil {
		vw, vh := m.viewport()
		if s := m.cv.sync; s.id != t.ID || s.w != vw || s.h != vh {
			m.panToFocus()
		}
	}
	m.fitList()
}

// toggleCanvas switches between the table view and the canvas. The
// focused table stays.
func (m *Model) toggleCanvas() {
	m.cv.on = !m.cv.on
	m.cv.jumping = false
	m.overlay = overlayNone
	if m.cv.on {
		if m.listOnly() {
			m.listToggled = !m.listToggled
		}
		m.focus = paneDetail
		m.panToFocus()
	} else {
		m.focus = paneDetail
	}
}

// canvasKey does the keys of the canvas screen. It reports false for a
// key that is not its own.
func (m *Model) canvasKey(k string) bool {
	switch k {
	case "esc", "backspace":
		switch {
		case m.filter != "":
			m.setFilter("")
		case m.listOnly():
			m.focusCanvas()
		default:
			m.toggleCanvas()
		}
	case "q", "v":
		m.toggleCanvas()
	case "tab":
		m.cyclePane()
	case "t":
		m.focusList()
	case "d":
		m.focusCanvas()
	case "x":
		if m.focused() != nil {
			m.toggleCanvas()
			m.openImpact()
		}
	case "c":
		if m.focused() != nil {
			m.toggleCanvas()
			m.mode, m.scroll, m.sel = modeDetail, 0, diagram.Selection{}
		}
	default:
		switch m.focus {
		case paneList:
			return m.canvasListKey(k)
		case paneNeigh:
			return m.neighKey(k)
		}
		return m.canvasPaneKey(k)
	}
	return true
}

// canvasPaneKey does the keys of the canvas pane.
func (m *Model) canvasPaneKey(k string) bool {
	vw, vh := m.viewport()
	switch k {
	case "h", "left":
		m.moveFocus(canvas.Left)
	case "l", "right":
		m.moveFocus(canvas.Right)
	case "k", "up":
		m.moveFocus(canvas.Up)
	case "j", "down":
		m.moveFocus(canvas.Down)
	case "H", "shift+left":
		m.panBy(-max(vw/2, 1), 0)
	case "L", "shift+right":
		m.panBy(max(vw/2, 1), 0)
	case "K", "shift+up":
		m.panBy(0, -max(vh/2, 1))
	case "J", "shift+down":
		m.panBy(0, max(vh/2, 1))
	case "0":
		m.centreOnFocus()
	case "enter":
		m.toggleCanvas()
	case "/":
		m.cv.jumping, m.cv.jump = true, ""
		if t := m.focused(); t != nil {
			m.cv.from = t.ID
		}
	case "g", "G":
		// not canvas keys
	default:
		return false
	}
	return true
}

// moveFocus moves the focus one table in a direction. The key that
// points back goes to the table that the last move left.
func (m *Model) moveFocus(d canvas.Dir) {
	t := m.focused()
	if t == nil {
		return
	}
	l := m.cv.last
	id := schema.TableID("")
	undo := l.to == t.ID && l.dir.Opposite() == d && l.from != ""
	if undo {
		id = l.from
	} else {
		id = m.layout().Nearest(t.ID, d)
	}
	if id == "" {
		return
	}
	m.setFocus(id)
	if m.focused() != nil && m.focused().ID == id {
		m.cv.last.from, m.cv.last.to, m.cv.last.dir = t.ID, id, d
		if n := len(m.trail); undo && n > 0 && m.trail[n-1] == id {
			m.trail = m.trail[:n-1] // the move back undoes the step
		} else {
			m.pushTrail(t.ID)
		}
	}
}

// maxTrail caps the path that Enter and the canvas moves build.
const maxTrail = 64

// pushTrail adds the table that a move left to the shared path.
func (m *Model) pushTrail(id schema.TableID) {
	m.trail = append(m.trail, id)
	if len(m.trail) > maxTrail {
		m.trail = m.trail[len(m.trail)-maxTrail:]
	}
}

// panBy pans the viewport by cells, inside the canvas. The focus stays.
func (m *Model) panBy(dx, dy int) {
	vw, vh := m.viewport()
	lay := m.layout()
	m.cv.pan.x = max(min(m.cv.pan.x+dx, lay.W-vw), 0)
	m.cv.pan.y = max(min(m.cv.pan.y+dy, lay.H-vh), 0)
}

// centreOnFocus pans to put the focused table in the middle.
func (m *Model) centreOnFocus() {
	t := m.focused()
	if t == nil {
		return
	}
	b, ok := m.layout().Box(t.ID)
	if !ok {
		return
	}
	vw, vh := m.viewport()
	m.cv.pan.x, m.cv.pan.y = 0, 0
	m.panBy(b.X-(vw-b.W)/2, b.Y-(vh-b.H)/2)
}

// setFocus focuses a table and pans to it.
func (m *Model) setFocus(id schema.TableID) {
	m.sel = diagram.Selection{}
	if m.goTo(id) {
		m.panToFocus()
	}
}

// jumpKey handles a key while the jump box has the keyboard.
func (m Model) jumpKey(msg tea.KeyPressMsg) Model {
	switch msg.String() {
	case "enter":
		m.cv.jumping = false
		if t := m.focused(); t != nil && t.ID != m.cv.from && m.cv.from != "" {
			m.pushTrail(m.cv.from)
		}
		return m
	case "esc":
		m.cv.jumping = false
		m.setFocus(m.cv.from)
		return m
	case "backspace":
		if m.cv.jump == "" {
			m.cv.jumping = false
			m.setFocus(m.cv.from)
			return m
		}
		_, n := utf8.DecodeLastRuneInString(m.cv.jump)
		m.cv.jump = m.cv.jump[:len(m.cv.jump)-n]
	default:
		if msg.Key().Text == "" {
			return m
		}
		m.cv.jump += msg.Key().Text
	}
	if id := m.layout().Match(m.cv.jump); id != "" {
		m.setFocus(id)
	}
	return m
}

// panToFocus keeps the focused table off the edge of the viewport. The
// view stays still until the table comes within 2 rows or 4 columns of
// the edge; then it moves the least that restores that room. A table
// off screen is brought in the same way. The first call centres.
func (m *Model) panToFocus() {
	t := m.focused()
	if t == nil {
		return
	}
	b, ok := m.layout().Box(t.ID)
	if !ok {
		return
	}
	vw, vh := m.viewport()
	const mx, my = 4, 2
	axis := func(pos, lo, size, view, room, total int, first bool) int {
		hi := lo + size
		switch {
		case first:
			pos = lo - (view-size)/2
		case lo-room < pos:
			pos = lo - room
		case hi+room > pos+view:
			pos = hi + room - view
		}
		if size+2*room > view {
			pos = lo - room
		}
		return max(min(pos, total-view), 0)
	}
	first := !m.cv.panned
	m.cv.pan.x = axis(m.cv.pan.x, b.X, b.W, vw, mx, m.layout().W, first)
	m.cv.pan.y = axis(m.cv.pan.y, b.Y, b.H, vh, my, m.layout().H, first)
	m.cv.panned = true
	m.cv.sync.id, m.cv.sync.w, m.cv.sync.h = t.ID, vw, vh
}

// canvasBody draws the canvas screen: the left pane when the list
// shows, and the canvas.
func (m *Model) canvasBody() []string {
	h := m.bodyHeight()
	if m.listOnly() {
		return m.leftPane(m.w, h)
	}
	rw := m.rightWidth()
	right := m.canvasPane(rw, h)
	if rw == m.w {
		return right
	}
	left := m.leftPane(listWidth, h)
	out := make([]string, h)
	for i := range out {
		out[i] = left[i] + right[i]
	}
	return out
}

// arrows are the marks that tell the canvas goes on: left, right, up, down.
func (m *Model) arrows() [4]string {
	if m.g.unicode {
		return [4]string{"◂", "▸", "▴", "▾"}
	}
	return [4]string{"<", ">", "^", "v"}
}

// canvasPane draws the canvas in a box w x h.
func (m *Model) canvasPane(w, h int) []string {
	focus := m.focus == paneDetail || !m.listShown()
	t := m.canvasFocus()
	if t == nil {
		return m.box("Canvas", m.centre([]string{m.st.paint(m.st.dim, m.emptyText())}, w-2, h-2), w, h, focus)
	}
	lay := m.layout()
	rows, ok := m.cv.drawn[t.ID]
	if !ok {
		rows = lay.Draw(t.ID, m.g.unicode, m.st.on).Render(m.charset(), m.paintCell)
		m.cv.drawn[t.ID] = rows
	}
	vw, vh := m.viewport()
	var lines []string
	for y := m.cv.pan.y; y < min(m.cv.pan.y+vh, len(rows)); y++ {
		lines = append(lines, ansi.Truncate(ansi.TruncateLeft(rows[y], m.cv.pan.x, ""), vw, ""))
	}
	head := "Canvas"
	if !m.listShown() { // no list beside the canvas: the title names the table
		head = m.g.cursor + " " + render.Label(m.s, t)
	}
	title := head
	if n := m.noteOf(t, ""); n != "" {
		title += "\t" + n
	}
	out := m.box(title, lines, w, h, focus)
	m.edgeMarks(out, t.ID, w, h)
	return out
}

// edgeMarks draws, in the border, the count of the edges of the focused
// table that leave the view on each side. When none leaves but the
// canvas goes on, it draws a plain mark instead.
func (m *Model) edgeMarks(out []string, id schema.TableID, w, h int) {
	lay := m.layout()
	vw, vh := m.viewport()
	px, py := m.cv.pan.x, m.cv.pan.y
	a := m.arrows()
	var n [4]int
	n[0], n[1], n[2], n[3] = lay.Off(id, px, py, vw, vh)
	more := [4]bool{px > 0, px+vw < lay.W, py > 0, py+vh < lay.H}
	put := func(row *string, x int, s string) {
		sw := ansi.StringWidth(s)
		*row = ansi.Truncate(*row, x, "") + m.st.paint(m.st.dim, s) + ansi.TruncateLeft(*row, x+sw, "")
	}
	text := [4]string{
		fmt.Sprintf("%s +%d", a[0], n[0]), fmt.Sprintf("+%d %s", n[1], a[1]),
		fmt.Sprintf("%s +%d", a[2], n[2]), fmt.Sprintf("+%d %s", n[3], a[3]),
	}
	any := n[0]+n[1]+n[2]+n[3] > 0
	// A count sits on the inner edge of the canvas, on a blank row near
	// the middle. A plain mark sits in the border.
	side := func(s string, x int, border bool) {
		sw := ansi.StringWidth(s)
		at := h / 2
		for d := 0; d < h-2 && !border; d++ {
			y := h/2 + (d+1)/2*(1-2*(d%2))
			if y >= 1 && y <= h-2 && blank(out[y], x, sw) {
				at = y
				break
			}
		}
		put(&out[at], x, s)
	}
	switch {
	case any && n[0] > 0:
		side(text[0], 1, false)
	case !any && more[0]:
		side(a[0], 0, true)
	}
	switch {
	case any && n[1] > 0:
		side(text[1], w-1-ansi.StringWidth(text[1]), false)
	case !any && more[1]:
		side(a[1], w-1, true)
	}
	// Top and bottom marks sit in the border, right of the title.
	end := ansi.StringWidth(strings.TrimRight(ansi.Strip(out[0]), "━─#=-+┓┐")) + 2
	topX := w - 2 - ansi.StringWidth(text[2])
	switch {
	case any && n[2] > 0 && topX >= end:
		put(&out[0], topX, text[2])
	case !any && more[2] && w*3/4 >= end:
		put(&out[0], w*3/4, a[2])
	}
	switch {
	case any && n[3] > 0:
		put(&out[h-1], w-2-ansi.StringWidth(text[3]), text[3])
	case !any && more[3]:
		put(&out[h-1], w/2, a[3])
	}
}

// blank reports whether w cells from x of a drawn row are spaces.
func blank(row string, x, w int) bool {
	cut := ansi.Truncate(ansi.TruncateLeft(row, x, ""), w, "")
	return strings.TrimSpace(ansi.Strip(cut)) == ""
}

// charset is the line charset for the look in use.
func (m *Model) charset() glyph.Charset {
	if m.g.unicode {
		return glyph.Unicode
	}
	return glyph.ASCII
}
