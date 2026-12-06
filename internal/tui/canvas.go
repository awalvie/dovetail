package tui

import (
	"fmt"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/canvas"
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
	layout  *canvas.Canvas
}

func (m *Model) layout() *canvas.Canvas {
	if m.cv.layout == nil {
		m.cv.layout = canvas.Layout(m.s)
	}
	return m.cv.layout
}

// viewport is the size of the canvas inside its border.
func (m *Model) viewport() (int, int) { return m.w - 2, m.bodyHeight() - 2 }

// toggleCanvas switches between the table view and the canvas. The
// focused table stays.
func (m *Model) toggleCanvas() {
	m.cv.on = !m.cv.on
	m.cv.jumping = false
	m.overlay = overlayNone
	if m.cv.on {
		m.panToFocus()
	} else {
		m.focus = paneDetail
	}
}

// canvasKey does the keys of the canvas. It reports false for a key
// that is not its own.
func (m *Model) canvasKey(k string) bool {
	switch k {
	case "h", "left":
		m.moveFocus(canvas.Left)
	case "l", "right":
		m.moveFocus(canvas.Right)
	case "k", "up":
		m.moveFocus(canvas.Up)
	case "j", "down":
		m.moveFocus(canvas.Down)
	case "enter":
		m.toggleCanvas()
	case "/":
		m.cv.jumping, m.cv.jump = true, ""
		if t := m.focused(); t != nil {
			m.cv.from = t.ID
		}
	case "tab":
		m.toggleCanvas()
	case "esc", "x", "c", "t", "d", "[", "backspace", "g", "G":
		// not canvas keys
	default:
		return false
	}
	return true
}

func (m *Model) moveFocus(d canvas.Dir) {
	t := m.focused()
	if t == nil {
		return
	}
	if id := m.layout().Nearest(t.ID, d); id != "" {
		m.setFocus(id)
	}
}

// setFocus focuses a table and pans to it.
func (m *Model) setFocus(id schema.TableID) {
	m.resetNav()
	if m.goTo(id) {
		m.panToFocus()
	}
}

// jumpKey handles a key while the jump box has the keyboard.
func (m Model) jumpKey(msg tea.KeyPressMsg) Model {
	switch msg.String() {
	case "enter":
		m.cv.jumping = false
		return m
	case "esc":
		m.cv.jumping = false
		m.setFocus(m.cv.from)
		return m
	case "backspace":
		if m.cv.jump != "" {
			_, n := utf8.DecodeLastRuneInString(m.cv.jump)
			m.cv.jump = m.cv.jump[:len(m.cv.jump)-n]
		}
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

// panToFocus moves the viewport the least that shows the focused table
// whole, with a little room round it. A table far off screen goes to
// the middle.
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
		case first || hi < pos-view || lo > pos+view*2:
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
}

// canvasBody draws the canvas in a box the size of the body.
func (m *Model) canvasBody() []string {
	h := m.bodyHeight()
	t := m.focused()
	if t == nil {
		return m.box("Canvas", []string{m.st.paint(m.st.dim, "No table to show.")}, m.w, h, true)
	}
	lay := m.layout()
	g := lay.Draw(t.ID, m.g.hub == "◆")
	rows := g.Render(m.charset(), m.paintCell)
	vw, vh := m.viewport()
	var lines []string
	for y := m.cv.pan.y; y < min(m.cv.pan.y+vh, len(rows)); y++ {
		lines = append(lines, ansi.Truncate(ansi.TruncateLeft(rows[y], m.cv.pan.x, ""), vw, ""))
	}
	title := fmt.Sprintf("Canvas %s %d tables %s %s", m.g.hubSep(), len(lay.Boxes), m.g.hubSep(), render.Label(m.s, t))
	return m.box(title, lines, m.w, h, true)
}

// charset is the line charset for the look in use.
func (m *Model) charset() glyph.Charset {
	if m.g.hub == "◆" {
		return glyph.Unicode
	}
	return glyph.ASCII
}
