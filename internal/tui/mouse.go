package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/diagram"
)

// Rows and columns that one wheel step moves on the canvas.
const (
	wheelRows = 3
	wheelCols = 6
)

// mouse does a mouse event. The wheel scrolls the help. It does nothing
// while another popup, the filter or the jump box is open, or when the
// screen is too small.
func (m Model) mouse(msg tea.MouseMsg) Model {
	if w, ok := msg.(tea.MouseWheelMsg); ok && m.overlay == overlayHelp && !m.tooSmall() {
		switch w.Mouse().Button {
		case tea.MouseWheelUp:
			m.helpWheel(-wheelRows)
		case tea.MouseWheelDown:
			m.helpWheel(wheelRows)
		}
		return m
	}
	if m.tooSmall() || m.overlay != overlayNone || m.filtering || m.cv.jumping {
		return m
	}
	if m.cv.on {
		m.canvasMouse(msg)
	} else {
		m.tableMouse(msg)
	}
	return m
}

// canvasMouse: the wheel pans, a drag pans, a click focuses a box.
func (m *Model) canvasMouse(msg tea.MouseMsg) {
	mo := msg.Mouse()
	if m.listShown() && (m.listOnly() || mo.X < listWidth) {
		switch msg.(type) {
		case tea.MouseWheelMsg:
			m.leftMouse(wheelStep(mo.Button), false, mo.Y)
		case tea.MouseClickMsg:
			if mo.Button == tea.MouseLeft {
				m.leftMouse(0, true, mo.Y)
			}
		}
		return
	}
	off := m.w - m.rightWidth() // columns of the left pane
	switch msg.(type) {
	case tea.MouseWheelMsg:
		dx, dy := 0, 0
		switch mo.Button {
		case tea.MouseWheelUp:
			dy = -wheelRows
		case tea.MouseWheelDown:
			dy = wheelRows
		case tea.MouseWheelLeft:
			dx = -wheelCols
		case tea.MouseWheelRight:
			dx = wheelCols
		}
		if mo.Mod&tea.ModShift != 0 {
			dx, dy = dy*wheelCols/wheelRows, 0
		}
		m.panBy(dx, dy)
	case tea.MouseClickMsg:
		if mo.Button == tea.MouseLeft {
			m.cv.drag.on, m.cv.drag.moved = true, false
			m.cv.drag.x, m.cv.drag.y = mo.X, mo.Y
			m.cv.drag.panX, m.cv.drag.panY = m.cv.pan.x, m.cv.pan.y
		}
	case tea.MouseMotionMsg:
		d := &m.cv.drag
		if !d.on {
			return
		}
		if mo.X != d.x || mo.Y != d.y {
			d.moved = true
		}
		m.cv.pan.x, m.cv.pan.y = d.panX, d.panY
		m.panBy(d.x-mo.X, d.y-mo.Y)
	case tea.MouseReleaseMsg:
		d := &m.cv.drag
		if !d.on {
			return
		}
		d.on = false
		if d.moved {
			return
		}
		// The canvas starts one row below the title bar and the border,
		// and one column in from the border.
		cx, cy := mo.X-1-off+m.cv.pan.x, mo.Y-2+m.cv.pan.y
		vw, vh := m.viewport()
		if mo.X < 1+off || mo.Y < 2 || mo.X-1-off >= vw || mo.Y-2 >= vh {
			return
		}
		if id, ok := m.layout().At(cx, cy); ok {
			prev := m.focused()
			m.setFocus(id)
			if now := m.focused(); prev != nil && now != nil && now.ID != prev.ID {
				m.pushTrail(prev.ID)
			}
		}
	}
}

// tableMouse: in the list the wheel moves the cursor and a click
// selects a row. In the right pane the wheel scrolls.
func (m *Model) tableMouse(msg tea.MouseMsg) {
	mo := msg.Mouse()
	inList := m.listShown() && (m.listOnly() || mo.X < listWidth)
	switch msg.(type) {
	case tea.MouseWheelMsg:
		n := wheelStep(mo.Button)
		switch {
		case inList:
			m.moveCursor(n)
		case m.canScroll() && m.mode != modeDiagram:
			m.scroll += n * wheelRows
			m.clampScroll()
		}
	case tea.MouseClickMsg:
		if !inList || mo.Button != tea.MouseLeft {
			return
		}
		if m.pickRow(mo.Y) {
			m.focus = paneList
		}
	}
}

// wheelStep is -1 for a wheel turn up, 1 for down, else 0.
func wheelStep(b tea.MouseButton) int {
	switch b {
	case tea.MouseWheelUp:
		return -1
	case tea.MouseWheelDown:
		return 1
	}
	return 0
}

// pickRow selects the list row on screen row y. It reports whether the
// click hit a table.
func (m *Model) pickRow(y int) bool {
	// Rows start below the title bar, the border, the filter line
	// and a blank line.
	i := m.listTop + y - 4
	rows := m.visibleRows()
	if y < 4 || y-4 >= m.listRowsHeight() || i >= len(rows) || !rows[i].selectable() {
		return false
	}
	m.cursor, m.scroll = i, 0
	m.sel = diagram.Selection{}
	m.resetNav()
	m.fitList()
	return true
}
